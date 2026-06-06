package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type WSHandler struct {
	hub *ws.Hub
	jwt *security.JWTManager
}

func NewWSHandler(hub *ws.Hub, jwt *security.JWTManager) *WSHandler {
	return &WSHandler{hub: hub, jwt: jwt}
}

func (h *WSHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	roomID, err := shared.ParseID(chi.URLParam(r, "id"))
	if err != nil {
		middleware.WriteError(w, apperr.Invalid("invalid room id"))
		return
	}
	_ = ws.Serve(h.hub, h.jwt, w, r, roomID)
}

// SubscribeLobby — canal en tiempo real con eventos del lobby:
// lobby_room_added / lobby_room_updated / lobby_room_removed. Lo usa la
// HomePage para refrescar la lista de salas públicas sin polling.
func (h *WSHandler) SubscribeLobby(w http.ResponseWriter, r *http.Request) {
	_ = ws.Serve(h.hub, h.jwt, w, r, ws.LobbyRoomID)
}
