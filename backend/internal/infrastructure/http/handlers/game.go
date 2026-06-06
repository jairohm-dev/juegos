package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	gameapp "juegoimpostor.local/backend/internal/application/game"
	"juegoimpostor.local/backend/internal/domain/game"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type GameHandler struct {
	svc *gameapp.Service
	hub *ws.Hub
	// OnVoteChanged se llama después de un cast/unvote exitoso. main.go inyecta
	// la lógica del votingTimer (reset settle + countdown) acá para evitar que
	// el handler conozca al timer directamente.
	OnVoteChanged func(roomID, roundID shared.ID)
	// OnDiscussionEnded se llama después de la ÚLTIMA pista, cuando la fase
	// de discusión termina. En lugar de abrir votación inmediatamente, main.go
	// arma un "extension poll" — los jugadores pueden pedir otra ronda. Si el
	// callback es nil, fallback al comportamiento antiguo (StartVoting directo).
	OnDiscussionEnded func(roomID, roundID shared.ID)
	// OnExtensionVote se llama cuando un jugador vota en el extension poll.
	OnExtensionVote func(roomID, roundID, voterID shared.ID, extend bool)
	// OnRoundStarted permite a main.go limpiar estado in-memory que vive por
	// "partida": contador de extensiones, votos viejos, etc.
	OnRoundStarted func(roomID, roundID shared.ID)
}

func NewGameHandler(svc *gameapp.Service, hub *ws.Hub) *GameHandler {
	return &GameHandler{svc: svc, hub: hub}
}

// StartRound — sólo el dueño.
func (h *GameHandler) StartRound(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	out, err := h.svc.StartRound(r.Context(), uid, roomID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}

	// Notificar a la sala sin revelar roles.
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventRoundStarted,
		RoomID: roomID,
		Payload: map[string]any{
			"round_id": out.Round.ID.String(),
		},
	})

	// Permite a main.go limpiar estado in-memory por partida (contador de
	// extensiones, polls activos, etc).
	if h.OnRoundStarted != nil {
		h.OnRoundStarted(roomID, out.Round.ID)
	}

	// Enviar el rol y la palabra/pista a cada jugador individualmente.
	for _, a := range out.Assignments {
		payload := buildRolePayload(out, a)
		uidCopy := a.UserID
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventRoleAssigned,
			RoomID: roomID,
			To:     &uidCopy,
			Payload: payload,
		})
	}

	// Anuncia el primer turno de discusión a toda la sala.
	if len(out.Round.TurnOrder) > 0 {
		first := out.Round.TurnOrder[0]
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventTurnChanged,
			RoomID: roomID,
			Payload: map[string]any{
				"round_id":           out.Round.ID.String(),
				"user_id":            first.String(),
				"discussion_round":   1,
				"total_rounds":       out.Round.CurrentDiscussionRound, // se actualiza en frontend con el room.discussion_rounds
			},
		})
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]string{
		"round_id": out.Round.ID.String(),
	})
}

// Clue: submitir la "pista" del turno actual.
func (h *GameHandler) Clue(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid round id")); return }

	var req dto.ClueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body")); return
	}
	if err := validator.Struct(req); err != nil { middleware.WriteError(w, err); return }

	out, err := h.svc.SubmitClue(r.Context(), uid, roomID, roundID, req.Content)
	if err != nil { middleware.WriteError(w, err); return }

	// 1) Anuncia el mensaje a toda la sala
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventClueSubmitted,
		RoomID: roomID,
		Payload: map[string]any{
			"id":               out.Message.ID.String(),
			"user_id":          out.Message.UserID.String(),
			"name":             out.Message.UserName,
			"avatar_char":      out.Message.UserAvatarChar,
			"avatar_bg":        out.Message.UserAvatarBg,
			"avatar_color":     out.Message.UserAvatarColor,
			"discussion_round": out.Message.DiscussionRound,
			"content":          out.Message.Content,
			"created_at":       out.Message.CreatedAt,
		},
	})

	// 2) Cambio de turno o cierre de discusión
	if out.DiscussionFinished {
		// Antes de abrir votación, le damos a los jugadores la oportunidad de
		// pedir UNA ronda más (extension poll). Si no hay callback (modo
		// legacy), fallback al StartVoting directo.
		if h.OnDiscussionEnded != nil {
			h.OnDiscussionEnded(roomID, roundID)
		} else {
			_ = h.svc.StartVoting(r.Context(), getRoomOwner(r.Context(), h.svc, roomID), roomID, roundID)
			h.hub.Broadcast(ws.Event{
				Type:   ws.EventVotingStarted,
				RoomID: roomID,
				Payload: map[string]any{"round_id": roundID.String()},
			})
		}
	} else if out.NextUserID != nil {
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventTurnChanged,
			RoomID: roomID,
			Payload: map[string]any{
				"round_id":         roundID.String(),
				"user_id":          out.NextUserID.String(),
				"discussion_round": out.NextDiscussionRound,
			},
		})
	}

	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// RequestEarlyVoting: el admin pide ir a votación. Si la discusión completó,
// abre votación directamente. Si no, dispara una solicitud que requiere mayoría.
func (h *GameHandler) RequestEarlyVoting(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid round id")); return }

	res, err := h.svc.RequestEarlyVoting(r.Context(), uid, roomID, roundID)
	if err != nil { middleware.WriteError(w, err); return }

	if res.DirectOpen {
		// El service ya llamó StartVoting; sólo notificamos a la sala.
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventVotingStarted,
			RoomID: roomID,
			Payload: map[string]any{"round_id": roundID.String()},
		})
		middleware.WriteJSON(w, http.StatusOK, map[string]any{"direct_open": true})
		return
	}

	// Pedimos confirmación a la sala. El admin ya votó SI.
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventVotingRequested,
		RoomID: roomID,
		From:   &uid,
		Payload: map[string]any{
			"round_id":     roundID.String(),
			"requested_by": uid.String(),
			"total":        res.Total,
			"threshold":    res.Total/2 + 1,
			"accepts":      1, // el admin
			"rejects":      0,
		},
	})
	middleware.WriteJSON(w, http.StatusAccepted, map[string]any{"direct_open": false})
}

// AnswerEarlyVoting: un jugador (incluido el admin) acepta o rechaza la solicitud.
func (h *GameHandler) AnswerEarlyVoting(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid round id")); return }

	var req dto.EarlyVotingAnswerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body")); return
	}

	out, err := h.svc.AnswerEarlyVoting(r.Context(), uid, roomID, roundID, req.Accept)
	if err != nil { middleware.WriteError(w, err); return }

	// Broadcast del estado actual a toda la sala
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventVotingVote,
		RoomID: roomID,
		From:   &uid,
		Payload: map[string]any{
			"round_id":  roundID.String(),
			"user_id":   uid.String(),
			"accept":    req.Accept,
			"accepts":   out.Accepts,
			"rejects":   out.Rejects,
			"total":     out.Total,
			"threshold": out.Threshold,
		},
	})

	if out.DidStart {
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventVotingStarted,
			RoomID: roomID,
			Payload: map[string]any{"round_id": roundID.String()},
		})
	} else if out.DidCancel {
		h.hub.Broadcast(ws.Event{
			Type:   ws.EventVotingCancelled,
			RoomID: roomID,
			Payload: map[string]any{"round_id": roundID.String(), "reason": "majority_rejected"},
		})
	}

	middleware.WriteJSON(w, http.StatusOK, out)
}

// Typing: WS de presencia "está escribiendo". No persiste nada.
func (h *GameHandler) Typing(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid room id")); return }
	var req dto.TypingRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventTyping,
		RoomID: roomID,
		Payload: map[string]any{"user_id": uid.String(), "is_typing": req.IsTyping},
	})
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// ListMessages: historial del chat de una ronda.
func (h *GameHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil { middleware.WriteError(w, apperr.Invalid("invalid round id")); return }
	msgs, err := h.svc.ListMessages(r.Context(), roundID)
	if err != nil { middleware.WriteError(w, err); return }
	out := make([]dto.MessageDTO, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, dto.MessageDTO{
			ID: m.ID.String(), UserID: m.UserID.String(),
			Name: m.UserName, AvatarChar: m.UserAvatarChar,
			AvatarBg: m.UserAvatarBg, AvatarColor: m.UserAvatarColor,
			DiscussionRound: m.DiscussionRound,
			Content: m.Content, CreatedAt: m.CreatedAt,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}

// helper: dueño actual de una sala (usado para auto-abrir votación tras última pista).
func getRoomOwner(ctx context.Context, svc *gameapp.Service, roomID shared.ID) shared.ID {
	// Es feo, pero StartVoting requiere actorID == owner. Como esto se llama
	// internamente al cerrar la discusión, usamos el propio dueño.
	return svc.OwnerOf(ctx, roomID)
}

func (h *GameHandler) StartVoting(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid round id"))
		return
	}
	if err := h.svc.StartVoting(r.Context(), uid, roomID, roundID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventVotingStarted,
		RoomID: roomID,
		Payload: map[string]any{"round_id": roundID.String()},
	})
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *GameHandler) Vote(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	var req dto.VoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	roundID, _ := shared.ParseID(req.RoundID)
	targetID, _ := shared.ParseID(req.TargetID)
	if err := h.svc.CastVote(r.Context(), uid, roomID, roundID, targetID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	h.broadcastVotingState(r.Context(), roomID, roundID)
	if h.OnVoteChanged != nil {
		h.OnVoteChanged(roomID, roundID)
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// Unvote: el jugador "desmarca" su voto. Se llama al hacer click sobre el mismo
// candidato que ya había elegido.
func (h *GameHandler) Unvote(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	roundIDStr := r.URL.Query().Get("round_id")
	roundID, err := shared.ParseID(roundIDStr)
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid round id"))
		return
	}
	if err := h.svc.Unvote(r.Context(), uid, roomID, roundID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	h.broadcastVotingState(r.Context(), roomID, roundID)
	if h.OnVoteChanged != nil {
		h.OnVoteChanged(roomID, roundID)
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// broadcastVotingState envía el snapshot completo de la votación (counts +
// votes_by_voter) a toda la sala. El frontend lo usa para mostrar el ✓ en mi
// voto y los contadores debajo de cada candidato.
func (h *GameHandler) broadcastVotingState(ctx context.Context, roomID, roundID shared.ID) {
	st, err := h.svc.LoadVotingState(ctx, roundID)
	if err != nil || st == nil {
		return
	}
	counts := map[string]int{}
	for k, v := range st.Counts {
		counts[k.String()] = v
	}
	votesByVoter := map[string]string{}
	for k, v := range st.VotesByVoter {
		votesByVoter[k.String()] = v.String()
	}
	h.hub.Broadcast(ws.Event{
		Type:   ws.EventVoteCast,
		RoomID: roomID,
		Payload: map[string]any{
			"round_id":       roundID.String(),
			"counts":         counts,
			"votes_by_voter": votesByVoter,
		},
	})
}

func (h *GameHandler) FinishRound(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid round id"))
		return
	}
	res, err := h.svc.FinishRound(r.Context(), uid, roomID, roundID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	payouts := map[string]float64{}
	for k, v := range res.Payouts {
		payouts[k.String()] = v
	}
	resp := dto.FinishRoundResponse{
		ImpostorsWon: res.ImpostorsWon,
		TotalPotUSD:  res.TotalPot,
		HouseFeeUSD:  res.HouseFee,
		Payouts:      payouts,
	}
	h.hub.Broadcast(ws.Event{
		Type: ws.EventRoundFinished, RoomID: roomID, Payload: resp,
	})
	middleware.WriteJSON(w, http.StatusOK, resp)
}

// ExtensionVote: voto del jugador en el "extension poll" (queremos más
// discusión o ir a votar). El service no maneja estado — el manager vive en
// main.go via OnExtensionVote. Body: {"extend": true|false}.
func (h *GameHandler) ExtensionVote(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	roundID, err := shared.ParseID(chi.URLParam(r, "round_id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid round id"))
		return
	}
	var req struct {
		Extend bool `json:"extend"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if h.OnExtensionVote != nil {
		h.OnExtensionVote(roomID, roundID, uid, req.Extend)
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// History — devuelve resumen de últimas N rondas de la sala con stats.
// Cualquier miembro autenticado puede verlo. Sin paginación por ahora — el
// query limita a 20 entradas (las más recientes).
func (h *GameHandler) History(w http.ResponseWriter, r *http.Request) {
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	rounds, err := h.svc.ListRoundsHistory(r.Context(), roomID, 20)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	resp := dto.RoomHistoryResponse{
		Rounds:      make([]dto.RoundHistoryEntry, 0, len(rounds)),
		TotalRounds: len(rounds),
	}
	for _, r := range rounds {
		if r.ImpostorsWon { resp.ImpostorWins++ } else { resp.CrewWins++ }
		imps := make([]dto.RoundHistoryImpostor, 0, len(r.Impostors))
		for _, i := range r.Impostors {
			imps = append(imps, dto.RoundHistoryImpostor{
				UserID:      i.UserID.String(),
				Name:        i.UserName,
				AvatarChar:  i.AvatarChar,
				AvatarBg:    i.AvatarBg,
				AvatarColor: i.AvatarColor,
			})
		}
		resp.Rounds = append(resp.Rounds, dto.RoundHistoryEntry{
			RoundID:      r.RoundID.String(),
			RoundNumber:  r.RoundNumber,
			FinishedAt:   r.FinishedAt,
			ImpostorsWon: r.ImpostorsWon,
			Word:         r.Word,
			CategoryName: r.CategoryName,
			Impostors:    imps,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, resp)
}

func buildRolePayload(out *gameapp.StartRoundOutput, a *game.Assignment) map[string]any {
	if a.Role == game.RoleImpostor {
		// Sólo enviamos las pistas que el dueño marcó como visibles.
		payload := map[string]any{
			"role":     "impostor",
			"round_id": out.Round.ID.String(),
		}
		if out.Room != nil && out.Room.Hint.ShowCategory && out.Pick != nil {
			payload["category"] = out.Pick.CategoryName
		}
		if out.Room != nil && out.Room.Hint.ShowFirstLetter {
			payload["hint_first"] = out.Word.FirstLetter
		}
		if out.Room != nil && out.Room.Hint.ShowLetterCount {
			payload["hint_length"] = out.Word.LetterCount
		}
		// Pistas específicas de la palabra — la mejora "no más sólo categoría".
		// Vienen como array de frases cortas (2-3) elegidas aleatoriamente.
		if out.Room != nil && out.Room.Hint.ShowWordHints && len(out.WordHints) > 0 {
			payload["word_hints"] = out.WordHints
		}
		// Resumen humano por si el cliente lo quiere para accesibilidad.
		bits := []string{}
		if out.Room != nil && out.Room.Hint.ShowCategory && out.Pick != nil {
			bits = append(bits, "tema "+out.Pick.CategoryName)
		}
		if out.Room != nil && out.Room.Hint.ShowFirstLetter {
			bits = append(bits, "empieza con "+out.Word.FirstLetter)
		}
		if out.Room != nil && out.Room.Hint.ShowLetterCount {
			bits = append(bits, fmt.Sprintf("%d letras", out.Word.LetterCount))
		}
		if len(bits) > 0 {
			payload["summary"] = "Pistas: " + strings.Join(bits, " · ")
		}
		return payload
	}
	// Crew: ve la palabra. Opcionalmente el tema para contexto.
	payload := map[string]any{
		"role":     "crew",
		"round_id": out.Round.ID.String(),
		"word":     out.Word.Text,
	}
	if out.Room != nil && out.Room.Hint.ShowCategory && out.Pick != nil {
		payload["category"] = out.Pick.CategoryName
	}
	return payload
}
