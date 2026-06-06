package ws

import (
	"encoding/json"
	"sync"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

// EventType es el tipo de mensaje que viaja por el WebSocket.
type EventType string

const (
	EventPlayerJoined    EventType = "player_joined"
	EventPlayerLeft      EventType = "player_left"
	// EventPlayerDisconnected se emite cuando un jugador pierde el WS DURANTE
	// una partida (in_progress / voting). NO lo saca de la sala — la lógica de
	// salida real espera un período de gracia (60s por defecto). El frontend
	// usa este evento para marcar el avatar como "offline / esperando..."
	EventPlayerDisconnected EventType = "player_disconnected"
	// EventPlayerReconnected se emite si el jugador vuelve antes de que expire
	// el grace period. Cancela el timer y el frontend remueve el indicador.
	EventPlayerReconnected  EventType = "player_reconnected"
	EventApprovalPending EventType = "approval_pending"
	EventApproved        EventType = "approved"
	EventRejected        EventType = "rejected"
	EventRoundStarted    EventType = "round_started"
	EventRoleAssigned    EventType = "role_assigned"     // PRIVADO: solo al destinatario
	EventDiscussionTick  EventType = "discussion_tick"
	EventTurnChanged     EventType = "turn_changed"
	EventClueSubmitted   EventType = "clue_submitted"
	EventTyping          EventType = "typing"
	// Eventos del "extension poll" — encuesta corta tras la última ronda de
	// discusión preguntando "¿otra ronda o vamos a votar?". Si la mayoría pide
	// más discusión, se suma una ronda extra. Si no, arranca la votación.
	EventExtensionPollStarted   EventType = "extension_poll_started"
	EventExtensionPollVote      EventType = "extension_poll_vote"
	EventExtensionPollResolved  EventType = "extension_poll_resolved"

	// ===== Tutti Frutti =====
	// Prefijo "tutti_" para distinguir del Impostor — eventualmente todos los
	// juegos van a usar su propio namespace para que el router del cliente
	// pueda multiplexar.
	EventTuttiRoundStarted    EventType = "tutti_round_started"
	EventTuttiAnswerUpdated   EventType = "tutti_answer_updated"
	EventTuttiStop            EventType = "tutti_stop"
	EventTuttiVoteUpdated     EventType = "tutti_vote_updated"
	EventTuttiRoundFinished   EventType = "tutti_round_finished"
	EventTuttiGameFinished    EventType = "tutti_game_finished"
	EventTuttiRoomUpdated     EventType = "tutti_room_updated"
	EventTuttiPlayerJoined    EventType = "tutti_player_joined"
	EventTuttiPlayerLeft      EventType = "tutti_player_left"
	// Lifecycle compartido con Impostor — mismas semánticas:
	EventTuttiPlayerDisconnected EventType = "tutti_player_disconnected"
	EventTuttiPlayerReconnected  EventType = "tutti_player_reconnected"
	EventTuttiAdminChanged       EventType = "tutti_admin_changed"
	EventTuttiRoomCancelled      EventType = "tutti_room_cancelled"
	EventTuttiApprovalPending    EventType = "tutti_approval_pending"
	EventTuttiApproved           EventType = "tutti_approved"
	EventTuttiRejected           EventType = "tutti_rejected"
	// Lobby live para gallery de Tutti (TuttiHomePage).
	EventLobbyTuttiRoomAdded   EventType = "lobby_tutti_room_added"
	EventLobbyTuttiRoomUpdated EventType = "lobby_tutti_room_updated"
	EventLobbyTuttiRoomRemoved EventType = "lobby_tutti_room_removed"

	EventVotingStarted   EventType = "voting_started"
	EventVoteCast        EventType = "vote_cast"
	// EventVotingCountdownStarted se dispara cuando hay un período breve sin
	// cambios de votación. El payload incluye duration_ms (10000 normalmente).
	// El frontend muestra el reloj. Si llega otro voto antes de expire, se
	// dispara EventVotingCountdownCancelled.
	EventVotingCountdownStarted   EventType = "voting_countdown_started"
	EventVotingCountdownCancelled EventType = "voting_countdown_cancelled"
	EventRoundFinished   EventType = "round_finished"
	EventChatMessage     EventType = "chat_message"
	EventAdminChanged    EventType = "admin_changed"
	EventRoomCancelled   EventType = "room_cancelled"
	EventRoomUpdated     EventType = "room_updated"
	EventVotingRequested EventType = "voting_requested"
	EventVotingVote      EventType = "voting_request_vote"
	EventVotingCancelled EventType = "voting_request_cancelled"
	// EventUserUpdated se broadcastea cuando un usuario edita su perfil.
	// El frontend actualiza nombre/avatar en la lista de jugadores en vivo.
	EventUserUpdated     EventType = "user_updated"

	// Eventos del canal LOBBY (sala virtual con ID = LobbyRoomID). Los clientes
	// suscritos a /ws/lobby los reciben para actualizar la lista de salas públicas
	// en tiempo real, sin polling.
	EventLobbyRoomAdded   EventType = "lobby_room_added"
	EventLobbyRoomUpdated EventType = "lobby_room_updated"
	EventLobbyRoomRemoved EventType = "lobby_room_removed"

	EventError           EventType = "error"
	EventPing            EventType = "ping"
	EventPong            EventType = "pong"
)

// LobbyRoomID es el "room ID" reservado para el canal de lobby. Es uuid.Nil
// (todo ceros) y nunca debe colisionar con una sala real porque la BD genera
// los UUIDs vía v4. Los clientes que se conectan a /ws/lobby reciben los
// eventos lobby_room_* en lugar de eventos de juego.
var LobbyRoomID = shared.ID{}

type Event struct {
	Type      EventType   `json:"type"`
	RoomID    shared.ID   `json:"room_id"`
	From      *shared.ID  `json:"from,omitempty"`
	To        *shared.ID  `json:"to,omitempty"`     // si está presente, sólo se entrega a ese usuario
	Payload   any         `json:"payload,omitempty"`
	Timestamp time.Time   `json:"ts"`
}

// PresenceEvent identifica eventos de presencia interna del Hub.
type PresenceEvent int

const (
	// PresenceUserLeftRoom se dispara cuando el usuario ya no tiene ninguna
	// conexión activa en una sala (perdió la última conexión).
	PresenceUserLeftRoom PresenceEvent = iota
	// PresenceRoomEmpty se dispara cuando una sala se queda sin ninguna conexión.
	PresenceRoomEmpty
	// PresenceUserJoinedRoom se dispara cuando un usuario obtiene su PRIMERA
	// conexión a una sala (no estaba antes, ahora sí).
	PresenceUserJoinedRoom
)

// PresenceCallback notifica eventos al servicio de aplicación.
// Se ejecuta en una goroutine separada, así que la implementación puede ser lenta.
type PresenceCallback func(ev PresenceEvent, roomID, userID shared.ID)

// Hub mantiene conexiones agrupadas por sala. Es seguro para concurrencia.
type Hub struct {
	mu       sync.RWMutex
	rooms    map[shared.ID]map[*Client]struct{}
	presence PresenceCallback
}

func NewHub() *Hub { return &Hub{rooms: map[shared.ID]map[*Client]struct{}{}} }

// SetPresence registra el callback de presencia. Llamar una vez al arranque.
func (h *Hub) SetPresence(cb PresenceCallback) { h.presence = cb }

func (h *Hub) join(c *Client) {
	h.mu.Lock()
	if _, ok := h.rooms[c.roomID]; !ok {
		h.rooms[c.roomID] = map[*Client]struct{}{}
	}
	// ¿Era la primera conexión de este usuario en esta sala?
	isFirstFromUser := true
	for other := range h.rooms[c.roomID] {
		if other.userID == c.userID {
			isFirstFromUser = false
			break
		}
	}
	h.rooms[c.roomID][c] = struct{}{}
	cb := h.presence
	h.mu.Unlock()

	// El lobby es una "sala virtual" sólo para fan-out; no aplica lógica de juego.
	if cb != nil && isFirstFromUser && c.roomID != LobbyRoomID {
		go cb(PresenceUserJoinedRoom, c.roomID, c.userID)
	}
}

func (h *Hub) leave(c *Client) {
	h.mu.Lock()
	userStillHasConn := false
	roomEmpty := false
	if conns, ok := h.rooms[c.roomID]; ok {
		delete(conns, c)
		for other := range conns {
			if other.userID == c.userID {
				userStillHasConn = true
				break
			}
		}
		if len(conns) == 0 {
			delete(h.rooms, c.roomID)
			roomEmpty = true
		}
	}
	cb := h.presence
	h.mu.Unlock()

	if cb == nil || c.roomID == LobbyRoomID {
		return
	}
	// Lanzamos en goroutines para no bloquear el writeLoop del WS.
	if !userStillHasConn {
		go cb(PresenceUserLeftRoom, c.roomID, c.userID)
	}
	if roomEmpty {
		go cb(PresenceRoomEmpty, c.roomID, c.userID)
	}
}

// Broadcast envía el evento a todos los clientes de la sala. Si Event.To está
// definido, sólo se entrega al usuario destinatario.
func (h *Hub) Broadcast(e Event) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	h.mu.RLock()
	conns := h.rooms[e.RoomID]
	clients := make([]*Client, 0, len(conns))
	for c := range conns {
		if e.To != nil && c.userID != *e.To {
			continue
		}
		clients = append(clients, c)
	}
	h.mu.RUnlock()
	for _, c := range clients {
		select {
		case c.send <- data:
		default:
			// si el buffer está lleno, cerramos para evitar back-pressure
			_ = c.Close()
		}
	}
}

// RoomSize devuelve el número de conexiones activas en una sala.
func (h *Hub) RoomSize(roomID shared.ID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[roomID])
}

// UniqueUsersInRoom cuenta usuarios distintos con al menos una conexión
// activa en la sala. Útil para reglas como "mínimo N jugadores en partida".
// Una persona con varias pestañas se cuenta una sola vez.
func (h *Hub) UniqueUsersInRoom(roomID shared.ID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	seen := map[shared.ID]struct{}{}
	for c := range h.rooms[roomID] {
		seen[c.userID] = struct{}{}
	}
	return len(seen)
}
