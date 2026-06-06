package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	roomapp "juegoimpostor.local/backend/internal/application/room"
	tuttiapp "juegoimpostor.local/backend/internal/application/tutti"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

// GamesHandler — dispatcher que cruza todos los juegos.
//
// Su propósito hoy es resolver un código de invitación cuando no sabemos a
// qué juego pertenece: por ejemplo el link `/r/CODE` que la JoinPage del
// frontend abre. Sin esto, el cliente tendría que probar el endpoint de cada
// juego uno por uno.
//
// Cuando se sumen más juegos basta con agregar otro `tryJoin` aquí.
type GamesHandler struct {
	roomSvc  *roomapp.Service
	tuttiSvc *tuttiapp.Service
	hub      *ws.Hub
}

func NewGamesHandler(roomSvc *roomapp.Service, tuttiSvc *tuttiapp.Service, hub *ws.Hub) *GamesHandler {
	return &GamesHandler{roomSvc: roomSvc, tuttiSvc: tuttiSvc, hub: hub}
}

type joinDispatchRequest struct {
	Code  string `json:"code"`
	Token string `json:"token"`
	Pin   string `json:"pin"`
}

type joinDispatchResponse struct {
	Game      string `json:"game"`       // "impostor" | "tutti"
	RoomID    string `json:"room_id"`
	RoomCode  string `json:"room_code"`
	Spectator bool   `json:"spectator"`
	Pending   bool   `json:"pending"`
}

// JoinByCode resuelve un code de invitación a través de TODOS los juegos
// registrados y ejecuta el join en el correcto.
//
// Algoritmo en 2 fases:
//
//   1. LOOKUP — Pregunta a cada svc si tiene una sala con ese code. SIN
//      side-effects (no agrega miembro). Esto evita confusiones del tipo
//      "el code X existe en Impostor llena Y en Tutti vacía". Sólo queremos
//      saber a qué juego pertenece.
//
//   2. JOIN — Una vez identificado el juego, ejecutamos el Join real ahí
//      (que sí valida pin, cupo, etc) y devolvemos los metadatos para que
//      el frontend navegue a `/games/{game}/rooms/{room_id}`.
//
// El token largo (legacy /join?token=...) sólo lo entiende Impostor.
func (h *GamesHandler) JoinByCode(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())

	var req joinDispatchRequest
	if r.Body != http.NoBody {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Code == "" {
		req.Code = r.URL.Query().Get("code")
	}
	if req.Token == "" {
		req.Token = r.URL.Query().Get("token")
	}
	if req.Code == "" && req.Token == "" {
		middleware.WriteError(w, apperr.Invalid("code or token required"))
		return
	}

	// ---- Path token: sólo Impostor lo tiene ----
	if req.Token != "" {
		out, err := h.roomSvc.Join(r.Context(), roomapp.JoinInput{
			UserID: uid, Token: req.Token, Pin: req.Pin,
		})
		if err != nil {
			middleware.WriteError(w, err)
			return
		}
		h.broadcastImpostorJoin(r.Context(), uid, out)
		middleware.WriteJSON(w, http.StatusOK, joinDispatchResponse{
			Game: "impostor", RoomID: out.Room.ID.String(),
			RoomCode: out.Room.Code, Pending: out.Pending,
		})
		return
	}

	// ---- Path code: LOOKUP en cada juego ----
	// Probamos en orden hasta encontrar. NO ejecutamos Join aún para no
	// causar inserts en juegos equivocados si por casualidad colisionara el code.
	if _, err := h.roomSvc.LookupRoomByCode(r.Context(), req.Code); err == nil {
		// Impostor lo tiene → ejecutar Join real allí.
		out, err := h.roomSvc.Join(r.Context(), roomapp.JoinInput{
			UserID: uid, Code: req.Code, Pin: req.Pin,
		})
		if err != nil {
			middleware.WriteError(w, err)
			return
		}
		h.broadcastImpostorJoin(r.Context(), uid, out)
		middleware.WriteJSON(w, http.StatusOK, joinDispatchResponse{
			Game: "impostor", RoomID: out.Room.ID.String(),
			RoomCode: out.Room.Code, Pending: out.Pending,
		})
		return
	}

	if _, err := h.tuttiSvc.LookupRoomByCode(r.Context(), req.Code); err == nil {
		out, err := h.tuttiSvc.Join(r.Context(), tuttiapp.JoinInput{
			UserID: uid, Code: req.Code,
		})
		if err != nil {
			middleware.WriteError(w, err)
			return
		}
		h.broadcastTuttiJoin(r.Context(), uid, out)
		middleware.WriteJSON(w, http.StatusOK, joinDispatchResponse{
			Game: "tutti", RoomID: out.Room.ID.String(),
			RoomCode: out.Room.Code, Spectator: out.Spectator,
		})
		return
	}

	middleware.WriteError(w, apperr.NotFound("room not found"))
}

// broadcastImpostorJoin — broadcastea player_joined al room del Impostor con
// datos hidratados del user.
func (h *GamesHandler) broadcastImpostorJoin(ctx context.Context, uid shared.ID, out *roomapp.JoinOutput) {
	if h.hub == nil || out == nil || out.Room == nil {
		return
	}
	payload := map[string]any{"user_id": uid.String()}
	if u, _ := h.roomSvc.UserRepo().GetByID(ctx, uid); u != nil {
		payload["name"] = u.Name
		payload["avatar_char"] = u.AvatarChar
		payload["avatar_bg"] = u.AvatarBg
		payload["avatar_color"] = u.AvatarColor
	}
	t := ws.EventPlayerJoined
	if out.Pending {
		t = ws.EventApprovalPending
	}
	h.hub.Broadcast(ws.Event{Type: t, RoomID: out.Room.ID, Payload: payload})
}

// broadcastTuttiJoin — broadcastea tutti_player_joined al room.
func (h *GamesHandler) broadcastTuttiJoin(ctx context.Context, uid shared.ID, out *tuttiapp.JoinOutput) {
	if h.hub == nil || out == nil || out.Room == nil {
		return
	}
	payload := map[string]any{"user_id": uid.String()}
	if u, _ := h.tuttiSvc.UsersRepo().GetByID(ctx, uid); u != nil {
		payload["name"] = u.Name
		payload["avatar_char"] = u.AvatarChar
		payload["avatar_bg"] = u.AvatarBg
		payload["avatar_color"] = u.AvatarColor
	}
	h.hub.Broadcast(ws.Event{
		Type: ws.EventTuttiPlayerJoined, RoomID: out.Room.ID, Payload: payload,
	})
}
