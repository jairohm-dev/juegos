package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	tuttiapp "juegoimpostor.local/backend/internal/application/tutti"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/tutti"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type TuttiHandler struct {
	svc *tuttiapp.Service
	hub *ws.Hub
	// OnExplicitLeave — inyectado por main.go: aplica la lógica de presence
	// (admin transfer + cancel sala vacía + lobby live update) inmediatamente
	// tras un leave manual, sin esperar el grace de 15s.
	OnExplicitLeave func(roomID, userID shared.ID)
}

func NewTuttiHandler(svc *tuttiapp.Service, hub *ws.Hub) *TuttiHandler {
	return &TuttiHandler{svc: svc, hub: hub}
}

// ===== mappers =====

func (h *TuttiHandler) toResponse(ctx context.Context, r *tutti.Room, ms []*tutti.Member) dto.TuttiRoomResponse {
	resp := dto.TuttiRoomResponse{
		ID:           r.ID.String(),
		Code:         r.Code,
		OwnerID:      r.OwnerID.String(),
		Name:         r.Name,
		Status:       string(r.Status),
		MaxPlayers:   r.MaxPlayers,
		TotalRounds:  r.TotalRounds,
		CurrentRound: r.CurrentRound,
		LetterMode:   string(r.LetterMode),
		Categories:   r.Categories,
		Visibility:   string(r.Visibility),
		InviteLink:   "/r/" + r.Code,
		JoinURL:      "/r/" + r.Code,
		CreatedAt:    r.CreatedAt,
	}
	if r.PrivateMode != nil {
		pm := string(*r.PrivateMode)
		resp.PrivateMode = &pm
	}
	// Hidrata datos del owner desde la lista de miembros si está.
	for _, m := range ms {
		if m.UserID == r.OwnerID {
			resp.OwnerName = m.UserName
			resp.OwnerAvatarChar = m.UserAvatarChar
			resp.OwnerAvatarBg = m.UserAvatarBg
			resp.OwnerAvatarColor = m.UserAvatarColor
			break
		}
	}
	// Si owner no estaba en la lista, intentamos via users repo.
	if resp.OwnerName == "" {
		if u, _ := h.svc.UsersRepo().GetByID(ctx, r.OwnerID); u != nil {
			resp.OwnerName = u.Name
			resp.OwnerAvatarChar = u.AvatarChar
			resp.OwnerAvatarBg = u.AvatarBg
			resp.OwnerAvatarColor = u.AvatarColor
		}
	}
	out := make([]dto.TuttiMemberDTO, 0, len(ms))
	count := 0
	for _, m := range ms {
		out = append(out, dto.TuttiMemberDTO{
			UserID:      m.UserID.String(),
			Name:        m.UserName,
			AvatarChar:  m.UserAvatarChar,
			AvatarBg:    m.UserAvatarBg,
			AvatarColor: m.UserAvatarColor,
			Status:      string(m.Status),
			Score:       m.Score,
		})
		if m.Status == tutti.MemberApproved || m.Status == tutti.MemberPlaying || m.Status == tutti.MemberSpectator {
			count++
		}
	}
	resp.Members = out
	resp.MembersCount = count

	// Current letter sólo si hay ronda en curso.
	if r.Status == tutti.StatusPlaying || r.Status == tutti.StatusVoting || r.Status == tutti.StatusResults {
		if rd, _ := h.svc.CurrentRound(ctx, r.ID); rd != nil {
			resp.CurrentLetter = rd.Letter
		}
	}
	return resp
}

func toAnswerDTO(a *tutti.Answer) dto.TuttiAnswerDTO {
	return dto.TuttiAnswerDTO{
		ID: a.ID.String(), UserID: a.UserID.String(),
		Category: a.Category, Text: a.Text, Points: a.Points,
	}
}

// ===== Handlers =====

func (h *TuttiHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	var req dto.CreateTuttiRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	createIn := tuttiapp.CreateInput{
		OwnerID:     uid,
		Name:        req.Name,
		MaxPlayers:  req.MaxPlayers,
		TotalRounds: req.TotalRounds,
		LetterMode:  tutti.LetterMode(req.LetterMode),
		Categories:  req.Categories,
		Visibility:  tutti.Visibility(req.Visibility),
	}
	if req.PrivateMode != "" {
		pm := tutti.PrivateMode(req.PrivateMode); createIn.PrivateMode = &pm
	}
	if req.Pin != "" {
		p := req.Pin; createIn.Pin = &p
	}
	out, err := h.svc.Create(r.Context(), createIn)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	_, ms, _ := h.svc.Get(r.Context(), out.Room.ID)
	resp := h.toResponse(r.Context(), out.Room, ms)

	// Avisa al canal LOBBY (pública o privada — el cliente filtra por tab).
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventLobbyTuttiRoomAdded,
			RoomID:  ws.LobbyRoomID,
			Payload: resp,
		})
	}

	middleware.WriteJSON(w, http.StatusCreated, resp)
}

func (h *TuttiHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	rm, ms, err := h.svc.Get(r.Context(), id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, h.toResponse(r.Context(), rm, ms))
}

func (h *TuttiHandler) ListPublic(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.svc.ListPublic(r.Context(), 50, 0)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	out := make([]dto.TuttiRoomResponse, 0, len(rooms))
	for _, rm := range rooms {
		_, ms, _ := h.svc.Get(r.Context(), rm.ID)
		out = append(out, h.toResponse(r.Context(), rm, ms))
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}

func (h *TuttiHandler) Join(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	var req dto.JoinTuttiRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	out, err := h.svc.Join(r.Context(), tuttiapp.JoinInput{
		UserID: uid, Code: req.Code, Pin: req.Pin,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	rm, ms, _ := h.svc.Get(r.Context(), out.Room.ID)
	resp := h.toResponse(r.Context(), rm, ms)

	if h.hub != nil {
		u, _ := h.svc.UsersRepo().GetByID(r.Context(), uid)
		payload := map[string]any{"user_id": uid.String()}
		if u != nil {
			payload["name"] = u.Name
			payload["avatar_char"] = u.AvatarChar
			payload["avatar_bg"] = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}
		t := ws.EventTuttiPlayerJoined
		if out.Pending {
			t = ws.EventTuttiApprovalPending
		}
		h.hub.Broadcast(ws.Event{Type: t, RoomID: out.Room.ID, Payload: payload})
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"room": resp, "spectator": out.Spectator, "pending": out.Pending,
	})
}

// Approve — el admin acepta o rechaza un miembro pending.
func (h *TuttiHandler) Approve(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.ApproveTuttiMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	targetID, _ := shared.ParseID(req.UserID)
	if err := h.svc.ApproveMember(r.Context(), uid, roomID, targetID, req.Approve); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		u, _ := h.svc.UsersRepo().GetByID(r.Context(), targetID)
		payload := map[string]any{"user_id": targetID.String()}
		if u != nil {
			payload["name"] = u.Name
			payload["avatar_char"] = u.AvatarChar
			payload["avatar_bg"] = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}
		t := ws.EventTuttiApproved
		if !req.Approve {
			t = ws.EventTuttiRejected
		}
		h.hub.Broadcast(ws.Event{Type: t, RoomID: roomID, To: &targetID, Payload: payload})
		if req.Approve {
			h.hub.Broadcast(ws.Event{Type: ws.EventTuttiPlayerJoined, RoomID: roomID, Payload: payload})
		}
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *TuttiHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.UpdateTuttiRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	in := tuttiapp.UpdateConfigInput{
		Name: req.Name, MaxPlayers: req.MaxPlayers, TotalRounds: req.TotalRounds,
		Categories: req.Categories,
	}
	if req.LetterMode != nil {
		v := tutti.LetterMode(*req.LetterMode); in.LetterMode = &v
	}
	if req.Visibility != nil {
		v := tutti.Visibility(*req.Visibility); in.Visibility = &v
	}
	if req.PrivateMode != nil {
		v := tutti.PrivateMode(*req.PrivateMode); in.PrivateMode = &v
	}
	if req.Pin != nil {
		in.Pin = req.Pin
	}
	rm, err := h.svc.UpdateConfig(r.Context(), uid, roomID, in)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	_, ms, _ := h.svc.Get(r.Context(), rm.ID)
	resp := h.toResponse(r.Context(), rm, ms)
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{Type: ws.EventTuttiRoomUpdated, RoomID: rm.ID, Payload: resp})
		// Lobby live: mientras la sala siga en un status visible, mantenemos
		// el card — el cliente filtra entre pública/privada por tab.
		listable := rm.Status == tutti.StatusLobby ||
			rm.Status == tutti.StatusPlaying ||
			rm.Status == tutti.StatusVoting ||
			rm.Status == tutti.StatusResults
		if listable {
			h.hub.Broadcast(ws.Event{
				Type: ws.EventLobbyTuttiRoomUpdated, RoomID: ws.LobbyRoomID, Payload: resp,
			})
		} else {
			h.hub.Broadcast(ws.Event{
				Type: ws.EventLobbyTuttiRoomRemoved, RoomID: ws.LobbyRoomID,
				Payload: map[string]any{"id": rm.ID.String()},
			})
		}
	}
	middleware.WriteJSON(w, http.StatusOK, resp)
}

func (h *TuttiHandler) StartRound(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.StartTuttiRoundRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	out, err := h.svc.StartRound(r.Context(), tuttiapp.StartRoundInput{
		ActorID: uid, RoomID: roomID, Letter: req.Letter,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type: ws.EventTuttiRoundStarted, RoomID: roomID,
			Payload: map[string]any{
				"round_id":      out.Round.ID.String(),
				"round_number":  out.Round.RoundNumber,
				"letter":        out.Round.Letter,
				"categories":    out.Room.Categories,
			},
		})
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"round_id": out.Round.ID.String(),
		"letter":   out.Round.Letter,
	})
}

func (h *TuttiHandler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.SubmitTuttiAnswerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	roundID, _ := shared.ParseID(req.RoundID)
	if err := h.svc.SubmitAnswer(r.Context(), uid, roomID, roundID, req.Category, req.Text); err != nil {
		middleware.WriteError(w, err)
		return
	}
	// Broadcast progress (sólo user + categoría — el texto se ve recién al STOP)
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type: ws.EventTuttiAnswerUpdated, RoomID: roomID,
			Payload: map[string]any{
				"user_id":  uid.String(),
				"category": req.Category,
			},
		})
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *TuttiHandler) CallStop(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.StopTuttiRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	roundID, _ := shared.ParseID(req.RoundID)
	if err := h.svc.CallStop(r.Context(), uid, roomID, roundID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		// Trae respuestas para mostrar en fase de voto
		answers, _ := h.svc.ListRoundAnswers(r.Context(), roundID)
		ansOut := make([]dto.TuttiAnswerDTO, 0, len(answers))
		for _, a := range answers {
			ansOut = append(ansOut, toAnswerDTO(a))
		}
		u, _ := h.svc.UsersRepo().GetByID(r.Context(), uid)
		payload := map[string]any{
			"round_id":  roundID.String(),
			"stopped_by_id": uid.String(),
			"answers":   ansOut,
		}
		if u != nil {
			payload["stopped_by_name"] = u.Name
		}
		h.hub.Broadcast(ws.Event{
			Type: ws.EventTuttiStop, RoomID: roomID, Payload: payload,
		})
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *TuttiHandler) Vote(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	var req dto.VoteTuttiRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	answerID, _ := shared.ParseID(req.AnswerID)
	if err := h.svc.VoteAnswer(r.Context(), uid, roomID, answerID, req.Approved); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		h.hub.Broadcast(ws.Event{
			Type: ws.EventTuttiVoteUpdated, RoomID: roomID,
			Payload: map[string]any{
				"answer_id": req.AnswerID,
				"voter_id":  uid.String(),
				"approved":  req.Approved,
			},
		})
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *TuttiHandler) FinishRound(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid round id"))
		return
	}
	out, err := h.svc.FinishRound(r.Context(), uid, roomID, roundID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	ansOut := make([]dto.TuttiAnswerDTO, 0, len(out.Answers))
	for _, a := range out.Answers {
		ansOut = append(ansOut, toAnswerDTO(a))
	}
	votesOut := make([]dto.TuttiVoteDTO, 0, len(out.Votes))
	for _, v := range out.Votes {
		votesOut = append(votesOut, dto.TuttiVoteDTO{
			AnswerID: v.AnswerID.String(), VoterID: v.VoterID.String(), Approved: v.Approved,
		})
	}
	resp := dto.FinishTuttiRoundResponse{GameOver: out.GameOver, Answers: ansOut, Votes: votesOut}
	if h.hub != nil {
		_, ms, _ := h.svc.Get(r.Context(), roomID)
		roomResp := h.toResponse(r.Context(), out.Room, ms)
		evt := ws.EventTuttiRoundFinished
		if out.GameOver {
			evt = ws.EventTuttiGameFinished
		}
		h.hub.Broadcast(ws.Event{
			Type:   evt,
			RoomID: roomID,
			Payload: map[string]any{
				"game_over": out.GameOver,
				"answers":   ansOut,
				"votes":     votesOut,
				"room":      roomResp,
			},
		})
	}
	middleware.WriteJSON(w, http.StatusOK, resp)
}

func (h *TuttiHandler) Reset(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	if err := h.svc.ResetGame(r.Context(), uid, roomID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		rm, ms, _ := h.svc.Get(r.Context(), roomID)
		h.hub.Broadcast(ws.Event{
			Type:    ws.EventTuttiRoomUpdated,
			RoomID:  roomID,
			Payload: h.toResponse(r.Context(), rm, ms),
		})
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *TuttiHandler) Leave(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid id"))
		return
	}
	if err := h.svc.Leave(r.Context(), uid, roomID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	if h.hub != nil {
		u, _ := h.svc.UsersRepo().GetByID(r.Context(), uid)
		payload := map[string]any{"user_id": uid.String()}
		if u != nil {
			payload["name"] = u.Name
			payload["avatar_char"] = u.AvatarChar
			payload["avatar_bg"] = u.AvatarBg
			payload["avatar_color"] = u.AvatarColor
		}
		h.hub.Broadcast(ws.Event{
			Type: ws.EventTuttiPlayerLeft, RoomID: roomID, Payload: payload,
		})
	}
	// Lógica de presence (admin transfer / cancelar sala vacía / lobby update)
	// se aplica inmediatamente — no esperamos el grace de 15s porque fue un
	// leave manual del jugador.
	if h.OnExplicitLeave != nil {
		h.OnExplicitLeave(roomID, uid)
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}
