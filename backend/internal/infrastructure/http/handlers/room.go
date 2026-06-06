package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"

	roomapp "juegoimpostor.local/backend/internal/application/room"
	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type RoomHandler struct {
	svc *roomapp.Service
	hub *ws.Hub
	// OnExplicitLeave se invoca cuando un usuario hace leave manual (click en
	// "salir"). Main.go aplica la lógica de juego (impostor → fin de ronda,
	// etc.) y cancela el timer de grace pendiente si lo había. Distinto al
	// flujo de desconexión por red (timer de 15s antes de aplicar).
	OnExplicitLeave func(roomID, userID shared.ID)
}

func NewRoomHandler(svc *roomapp.Service, hub *ws.Hub) *RoomHandler {
	return &RoomHandler{svc: svc, hub: hub}
}

func (h *RoomHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	var req dto.CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	cats := make([]shared.ID, 0, len(req.CategoryIDs))
	for _, s := range req.CategoryIDs {
		id, err := shared.ParseID(s)
		if err != nil {
			middleware.WriteError(w, apperr.Invalid("invalid category id"))
			return
		}
		cats = append(cats, id)
	}

	visibility := room.Visibility(req.Visibility)
	if visibility == "" {
		visibility = room.VisibilityPublic
	}
	var pm *room.PrivateMode
	if req.PrivateMode != "" {
		m := room.PrivateMode(req.PrivateMode)
		pm = &m
	}
	var pin *string
	if req.Pin != "" {
		pin = &req.Pin
	}

	out, err := h.svc.Create(r.Context(), roomapp.CreateInput{
		OwnerID:             uid,
		Name:                req.Name,
		MaxPlayers:          req.MaxPlayers,
		ImpostorsCount:      req.ImpostorsCount,
		DiscussionRounds:    req.DiscussionRounds,
		HintShowCategory:    req.HintShowCategory,
		HintShowFirstLetter: req.HintShowFirstLetter,
		HintShowLetterCount: req.HintShowLetterCount,
		HintShowWordHints:   req.HintShowWordHints,
		Visibility:          visibility,
		PrivateMode:         pm,
		Pin:                 pin,
		IsBetting:           req.IsBetting,
		BetAmount:           req.BetAmount,
		BetCurrency:         req.BetCurrency,
		CategoryIDs:         cats,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	resp := ToRoomResponse(out.Room, nil, out.InviteLink, out.JoinURL)
	ApplyRoomExtras(&resp, h.svc.LoadExtras(r.Context(), out.Room, nil))

	// Avisa al canal LOBBY para que las HomePages la vean. Privadas también
	// se broadcastean — el cliente las muestra en el tab "Privadas" y exige
	// PIN/aprobación al unirse.
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventLobbyRoomAdded,
			RoomID:  ws.LobbyRoomID,
			Payload: resp,
		})
	}

	middleware.WriteJSON(w, http.StatusCreated, resp)
}

func (h *RoomHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	rm, ms, err := h.svc.Get(r.Context(), id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	resp := ToRoomResponse(rm, ms, "/r/"+rm.Code, "/r/"+rm.Code)
	ApplyRoomExtras(&resp, h.svc.LoadExtras(r.Context(), rm, ms))
	middleware.WriteJSON(w, http.StatusOK, resp)
}

func (h *RoomHandler) ListPublic(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit == 0 {
		limit = 50
	}
	rms, err := h.svc.ListPublic(r.Context(), limit, offset)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	out := make([]dto.RoomResponse, 0, len(rms))
	exs := h.svc.LoadExtrasBatch(r.Context(), rms)
	for i, rm := range rms {
		resp := ToRoomResponse(rm, nil, "/r/"+rm.Code, "/r/"+rm.Code)
		ApplyRoomExtras(&resp, exs[i])
		out = append(out, resp)
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}

func (h *RoomHandler) Join(w http.ResponseWriter, r *http.Request) {
	uid, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		// Invitado: devolvemos paths relativos. El frontend prepende el origin
		// para construir la URL absoluta del redirect.
		token := r.URL.Query().Get("token")
		code := r.URL.Query().Get("code")
		// Para el redirect de login preservamos sólo el code en /r/{code}.
		// El token largo nunca se expone al usuario, así que si llegó un token
		// (por links viejos cacheados) se traduce a la sala antes de redirigir.
		next := "/"
		switch {
		case code != "":
			next = "/r/" + code
		case token != "":
			// Resuelve el token a un code y redirige a /r/{code}.
			if rm, err := h.svc.RoomByInviteToken(r.Context(), token); err == nil && rm != nil {
				next = "/r/" + rm.Code
			}
		}
		middleware.WriteJSON(w, http.StatusUnauthorized, map[string]string{
			"code":     "unauthorized",
			"message":  "login required to join",
			"redirect": "/login?next=" + url.QueryEscape(next),
		})
		return
	}

	var req dto.JoinRoomRequest
	if r.Body != http.NoBody {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Code == "" {
		req.Code = r.URL.Query().Get("code")
	}
	if req.Token == "" {
		req.Token = r.URL.Query().Get("token")
	}

	out, err := h.svc.Join(r.Context(), roomapp.JoinInput{
		UserID: uid, Code: req.Code, Token: req.Token, Pin: req.Pin,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}

	// notifica al hub
	if h.hub != nil {
		evtType := ws.EventPlayerJoined
		if out.Pending {
			evtType = ws.EventApprovalPending
		}
		// Trae el perfil del usuario para enriquecer el evento (nombre + avatar)
		u, _ := h.svc.UserRepo().GetByID(r.Context(), uid)
		payload := map[string]any{
			"user_id": uid.String(),
			"status":  string(out.Member.Status),
		}
		if u != nil {
			payload["name"]         = u.Name
			payload["avatar_char"]  = u.AvatarChar
			payload["avatar_bg"]    = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}
		h.hub.Broadcast(ws.Event{
			Type:    evtType,
			RoomID:  out.Room.ID,
			From:    &uid,
			Payload: payload,
		})
	}

	roomResp := ToRoomResponse(out.Room, nil, "/r/"+out.Room.Code, "/r/"+out.Room.Code)
	ApplyRoomExtras(&roomResp, h.svc.LoadExtras(r.Context(), out.Room, nil))
	resp := dto.JoinRoomResponse{
		Room:    &roomResp,
		Pending: out.Pending,
	}

	// Cambio de count → refresh en vivo en el lobby (público O privado).
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventLobbyRoomUpdated,
			RoomID:  ws.LobbyRoomID,
			Payload: roomResp,
		})
	}

	middleware.WriteJSON(w, http.StatusOK, resp)
}

// Update permite al dueño cambiar la configuración mientras la sala esté en lobby.
func (h *RoomHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	var req dto.UpdateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}

	in := roomapp.UpdateConfigInput{
		Name:                req.Name,
		MaxPlayers:          req.MaxPlayers,
		ImpostorsCount:      req.ImpostorsCount,
		DiscussionRounds:    req.DiscussionRounds,
		HintShowCategory:    req.HintShowCategory,
		HintShowFirstLetter: req.HintShowFirstLetter,
		HintShowLetterCount: req.HintShowLetterCount,
		HintShowWordHints:   req.HintShowWordHints,
		Pin:                 req.Pin,
		IsBetting:           req.IsBetting,
		BetAmount:           req.BetAmount,
		BetCurrency:         req.BetCurrency,
	}
	if req.Visibility != nil {
		v := room.Visibility(*req.Visibility); in.Visibility = &v
	}
	if req.PrivateMode != nil {
		pm := room.PrivateMode(*req.PrivateMode); in.PrivateMode = &pm
	}
	if req.CategoryIDs != nil {
		ids := make([]shared.ID, 0, len(req.CategoryIDs))
		for _, s := range req.CategoryIDs {
			id, err := shared.ParseID(s)
			if err != nil {
				middleware.WriteError(w, apperr.Invalid("invalid category id"))
				return
			}
			ids = append(ids, id)
		}
		in.CategoryIDs = ids
	}

	out, err := h.svc.UpdateConfig(r.Context(), uid, roomID, in)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}

	// Cargar miembros para el response completo
	_, members, _ := h.svc.Get(r.Context(), roomID)
	resp := ToRoomResponse(out, members,
		"/r/"+out.Code,
		"/r/"+out.Code)
	ApplyRoomExtras(&resp, h.svc.LoadExtras(r.Context(), out, members))

	// Notifica a toda la sala el cambio de config para que actualicen su UI.
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventRoomUpdated,
			RoomID: out.ID,
			From:   &uid,
			Payload: resp, // mismo shape que GET /rooms/{id}
		})

		// Lobby: avisa a las HomePages. Mientras la sala siga en un estado
		// "visible" (lobby/in_progress/voting) la mantenemos en la lista —
		// privada o pública, el cliente decide en qué tab mostrarla.
		visible := out.Status == room.StatusLobby ||
			out.Status == room.StatusInProgress ||
			out.Status == room.StatusVoting
		if visible {
			h.hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyRoomUpdated,
				RoomID:  ws.LobbyRoomID,
				Payload: resp,
			})
		} else {
			h.hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyRoomRemoved,
				RoomID:  ws.LobbyRoomID,
				Payload: map[string]any{"id": out.ID.String()},
			})
		}
	}

	middleware.WriteJSON(w, http.StatusOK, resp)
}

func (h *RoomHandler) Approve(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	var req dto.ApproveMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	target, err := shared.ParseID(req.UserID)
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid user id"))
		return
	}
	if err := h.svc.ApproveMember(r.Context(), uid, roomID, target, req.Approve); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		// Datos del usuario aprobado/rechazado para enriquecer los eventos.
		u, _ := h.svc.UserRepo().GetByID(r.Context(), target)
		payload := map[string]any{"user_id": target.String()}
		if u != nil {
			payload["name"]         = u.Name
			payload["avatar_char"]  = u.AvatarChar
			payload["avatar_bg"]    = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}

		// 1) Privado al destinatario: enterarse de su nuevo estado.
		t := ws.EventApproved
		if !req.Approve {
			t = ws.EventRejected
		}
		h.hub.Broadcast(ws.Event{
			Type: t, RoomID: roomID, From: &uid, To: &target, Payload: payload,
		})

		// 2) Si fue aprobado, avisa a toda la sala para que aparezca el avatar.
		if req.Approve {
			h.hub.Broadcast(ws.Event{
				Type: ws.EventPlayerJoined, RoomID: roomID, From: &uid, Payload: payload,
			})
		}
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// Leave: el usuario abandona la sala explícitamente. Marca status='left' y
// notifica a la sala. El WS sigue conectado hasta que el cliente lo cierre.
func (h *RoomHandler) Leave(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }

	if err := h.svc.Leave(r.Context(), uid, roomID); err != nil {
		middleware.WriteError(w, err); return
	}

	// Broadcast a la sala
	if h.hub != nil {
		payload := map[string]any{"user_id": uid.String()}
		if u, _ := h.svc.UserRepo().GetByID(r.Context(), uid); u != nil {
			payload["name"]         = u.Name
			payload["avatar_char"]  = u.AvatarChar
			payload["avatar_bg"]    = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventPlayerLeft,
			RoomID:  roomID,
			From:    &uid,
			Payload: payload,
		})
	}

	// Si era leave EXPLÍCITO durante una partida, aplicamos lógica de juego
	// inmediatamente (no esperamos el grace de 15s). main.go inyecta acá la
	// función applyPostLeave + cancelación del timer si lo había.
	if h.OnExplicitLeave != nil {
		h.OnExplicitLeave(roomID, uid)
	}

	if h.hub != nil {
		// Refresca el card en la home (members_count cambia) — pública o privada.
		if rm, ms, err := h.svc.Get(r.Context(), roomID); err == nil {
			roomResp := ToRoomResponse(rm, ms, "/r/"+rm.Code, "/r/"+rm.Code)
			ApplyRoomExtras(&roomResp, h.svc.LoadExtras(r.Context(), rm, ms))
			h.hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyRoomUpdated,
				RoomID:  ws.LobbyRoomID,
				Payload: roomResp,
			})
		}
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// MemberAction permite al admin: kick, spectator, player.
// Sólo en lobby.
func (h *RoomHandler) MemberAction(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }
	targetID, err := shared.ParseID(chi.URLParam(r, "user_id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid user id")); return }

	var req dto.MemberActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body")); return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err); return
	}

	switch req.Action {
	case "kick":
		if err := h.svc.KickMember(r.Context(), uid, roomID, targetID); err != nil {
			middleware.WriteError(w, err); return
		}
	case "spectator":
		if err := h.svc.SetMemberSpectator(r.Context(), uid, roomID, targetID, true); err != nil {
			middleware.WriteError(w, err); return
		}
	case "player":
		if err := h.svc.SetMemberSpectator(r.Context(), uid, roomID, targetID, false); err != nil {
			middleware.WriteError(w, err); return
		}
	default:
		middleware.WriteError(w, apperr.Invalid("unknown action"))
		return
	}

	// Hidratar info del afectado y notificar a toda la sala.
	if h.hub != nil {
		u, _ := h.svc.UserRepo().GetByID(r.Context(), targetID)
		payload := map[string]any{"user_id": targetID.String(), "action": req.Action}
		if u != nil {
			payload["name"] = u.Name
		}
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventPlayerJoined, // reusamos para forzar reload
			RoomID:  roomID,
			From:    &uid,
			Payload: payload,
		})
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func ptrRoom(v dto.RoomResponse) *dto.RoomResponse { return &v }
