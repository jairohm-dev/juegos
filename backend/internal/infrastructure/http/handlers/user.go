package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	gameapp "juegoimpostor.local/backend/internal/application/game"
	roomapp "juegoimpostor.local/backend/internal/application/room"
	userapp "juegoimpostor.local/backend/internal/application/user"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/validator"
)

type UserHandler struct {
	svc     *userapp.Service
	rooms   *roomapp.Service
	games   *gameapp.Service
	hub     *ws.Hub
}

func NewUserHandler(svc *userapp.Service, rooms *roomapp.Service, games *gameapp.Service, hub *ws.Hub) *UserHandler {
	return &UserHandler{svc: svc, rooms: rooms, games: games, hub: hub}
}

func (h *UserHandler) Me(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	u, err := h.svc.GetMe(r.Context(), uid)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, ToUserResponse(u))
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	var req dto.UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid body"))
		return
	}
	if err := validator.Struct(req); err != nil {
		middleware.WriteError(w, err)
		return
	}
	u, err := h.svc.UpdateProfile(r.Context(), uid, userapp.UpdateProfileInput{
		Name:         req.Name,
		CountryCode:  req.CountryCode,
		CurrencyCode: req.CurrencyCode,
		AvatarURL:    req.AvatarURL,
		AvatarChar:   req.AvatarChar,
		AvatarBg:     req.AvatarBg,
		AvatarColor:  req.AvatarColor,
		LangCode:     req.LangCode,
	})
	if err != nil {
		middleware.WriteError(w, err)
		return
	}

	// Propaga el cambio a TODAS las salas donde el usuario es miembro activo.
	// Los otros jugadores verán el nuevo nombre/avatar en tiempo real.
	if h.hub != nil && h.rooms != nil {
		if roomIDs, err := h.rooms.RoomsWithUser(r.Context(), uid); err == nil {
			payload := map[string]any{
				"user_id":      u.ID.String(),
				"name":         u.Name,
				"avatar_char":  u.AvatarChar,
				"avatar_bg":    u.AvatarBg,
				"avatar_color": u.AvatarColor,
			}
			for _, rid := range roomIDs {
				h.hub.Broadcast(ws.Event{
					Type:    ws.EventUserUpdated,
					RoomID:  rid,
					Payload: payload,
				})
			}
		}
	}

	middleware.WriteJSON(w, http.StatusOK, ToUserResponse(u))
}

func (h *UserHandler) ListDevices(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	devs, err := h.svc.ListDevices(r.Context(), uid)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	out := make([]dto.DeviceResponse, 0, len(devs))
	for _, d := range devs {
		out = append(out, ToDeviceResponse(d))
	}
	middleware.WriteJSON(w, http.StatusOK, out)
}

func (h *UserHandler) RevokeDevice(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())
	devID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid device id"))
		return
	}
	if err := h.svc.RevokeDevice(r.Context(), uid, devID); err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusNoContent, nil)
}

// Stats — estadísticas all-time del usuario por juego.
//
// Diseñado para ser extensible cuando se sumen más juegos: en lugar de un
// endpoint distinto por juego, devolvemos un mapa {game_id: {...}}. Hoy sólo
// está poblado el `impostor`. Para nuevos juegos, sumar entries acá y exponer
// su propio repo method (similar a ImpostorStatsForUser).
//
// Si el usuario nunca jugó un juego, sus stats están en ceros (no se omiten).
func (h *UserHandler) Stats(w http.ResponseWriter, r *http.Request) {
	uid, _ := middleware.UserIDFromContext(r.Context())

	resp := dto.UserStatsResponse{
		Games: map[string]any{},
	}

	if h.games != nil {
		if s, err := h.games.ImpostorStatsForUser(r.Context(), uid); err == nil && s != nil {
			level := impostorLevel(s.RoundsPlayed, s.ImpostorWins, s.CrewWins)
			winRate := 0.0
			totalWins := s.ImpostorWins + s.CrewWins
			if s.RoundsPlayed > 0 {
				winRate = float64(totalWins) / float64(s.RoundsPlayed)
			}
			liarRate := 0.0
			if s.TimesImpostor > 0 {
				liarRate = float64(s.ImpostorWins) / float64(s.TimesImpostor)
			}
			resp.Games["impostor"] = dto.ImpostorStatsDTO{
				RoundsPlayed:  s.RoundsPlayed,
				TimesImpostor: s.TimesImpostor,
				ImpostorWins:  s.ImpostorWins,
				CrewWins:      s.CrewWins,
				TotalWins:     totalWins,
				WinRate:       roundFloat(winRate, 2),
				LiarRate:      roundFloat(liarRate, 2),
				Level:         level,
				FirstPlayedAt: s.FirstPlayedAt,
				LastPlayedAt:  s.LastPlayedAt,
			}
		}
	}

	middleware.WriteJSON(w, http.StatusOK, resp)
}

// impostorLevel deriva una "categoría" del jugador a partir de cuánto jugó y
// qué tan bien le va. Reglas simples para que sea legible — no balance fino.
func impostorLevel(played, impostorWins, crewWins int) string {
	if played == 0 {
		return "novato"
	}
	totalWins := impostorWins + crewWins
	wr := float64(totalWins) / float64(played)
	switch {
	case played >= 80 && wr >= 0.65:
		return "leyenda"
	case played >= 40 && wr >= 0.55:
		return "experto"
	case played >= 15 && wr >= 0.45:
		return "intermedio"
	case played >= 5:
		return "aprendiz"
	default:
		return "novato"
	}
}

func roundFloat(v float64, decimals int) float64 {
	mult := 1.0
	for i := 0; i < decimals; i++ { mult *= 10 }
	return float64(int(v*mult+0.5)) / mult
}
