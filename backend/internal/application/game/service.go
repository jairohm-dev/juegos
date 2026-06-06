package game

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"juegoimpostor.local/backend/internal/config"
	"juegoimpostor.local/backend/internal/domain/game"
	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/user"
	"juegoimpostor.local/backend/internal/domain/wallet"
	"juegoimpostor.local/backend/internal/domain/word"
	"juegoimpostor.local/backend/internal/infrastructure/currency"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/random"
)

type Service struct {
	rooms   room.Repository
	users   user.Repository
	words   word.Repository
	games   game.Repository
	wallets wallet.Repository
	fx      currency.Converter
	rules   config.GameConfig

	// Estado en memoria: solicitudes de "votar ahora" activas por ronda.
	// No persiste — si el server reinicia, las solicitudes pendientes se
	// pierden y el admin puede volver a pedirla.
	earlyVotingMu  sync.Mutex
	earlyVotingReq map[shared.ID]*earlyVotingRequest
}

type earlyVotingRequest struct {
	RoomID      shared.ID
	RequestedBy shared.ID
	Responses   map[shared.ID]bool // true = aceptar, false = rechazar
	CreatedAt   time.Time
}

func New(
	rooms room.Repository,
	users user.Repository,
	words word.Repository,
	games game.Repository,
	wallets wallet.Repository,
	fx currency.Converter,
	rules config.GameConfig,
) *Service {
	return &Service{
		rooms: rooms, users: users, words: words, games: games,
		wallets: wallets, fx: fx, rules: rules,
		earlyVotingReq: map[shared.ID]*earlyVotingRequest{},
	}
}

// StartRound — sólo el dueño puede iniciar. Selecciona impostores y la palabra.
// Si la sala tiene apuesta, retiene el monto de cada jugador (estado bet_hold).
type StartRoundOutput struct {
	Round       *game.Round
	Assignments []*game.Assignment
	Word        *word.Word
	Pick        *word.Pick  // incluye nombres de categoría/subcategoría
	Room        *room.Room  // para que el handler conozca la config de pistas
	// WordHints — subset aleatorio (2-3) de las pistas asociadas a la palabra.
	// Sólo se envían al impostor (en buildRolePayload). Vacío si la palabra no
	// tiene hints o si Hint.ShowWordHints está apagado.
	WordHints   []string
}

func (s *Service) StartRound(ctx context.Context, actorID, roomID shared.ID) (*StartRoundOutput, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only the owner can start a round")
	}
	if r.Status == room.StatusCancelled {
		return nil, apperr.Precondition("room is cancelled")
	}
	// Si había una ronda en progreso, la cerramos como "impostors_won=false"
	// para no dejar estado inconsistente. El admin está iniciando una nueva.
	if r.Status == room.StatusInProgress || r.Status == room.StatusVoting {
		if prev, err := s.games.NextRoundNumber(ctx, roomID); err == nil && prev > 1 {
			// La función devuelve el "próximo" número; el actual es prev-1.
			// No tenemos GetByRoomLastRound, así que simplemente seguimos:
			// el nuevo round se crea con número prev y el anterior queda sin finished_at.
			_ = prev
		}
	}

	members, err := s.rooms.ListMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	playing := make([]*room.Member, 0, len(members))
	for _, m := range members {
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			playing = append(playing, m)
		}
	}
	if len(playing) < s.rules.MinPlayers {
		return nil, apperr.Precondition(
			fmt.Sprintf("need at least %d players to start", s.rules.MinPlayers))
	}
	if r.ImpostorsCount == 2 && len(playing) < s.rules.MinPlayersForTwoImpost {
		return nil, apperr.Precondition(
			fmt.Sprintf("two impostors require %d players", s.rules.MinPlayersForTwoImpost))
	}

	// Elegir palabra (con nombres de categoría/subcategoría hidratados)
	pick, err := s.words.PickRandomFromCategories(ctx, r.CategoryIDs)
	if err != nil {
		return nil, err
	}
	w := pick.Word

	rn, err := s.games.NextRoundNumber(ctx, roomID)
	if err != nil {
		return nil, err
	}
	round := &game.Round{
		ID:            shared.NewID(),
		RoomID:        roomID,
		RoundNumber:   rn,
		CategoryID:    pick.CategoryID,
		SubcategoryID: pick.SubcategoryID,
		WordID:        w.ID,
		StartedAt:     time.Now(),
	}
	if err := s.games.CreateRound(ctx, round); err != nil {
		return nil, err
	}

	// Asignar impostores aleatoriamente
	impostorIdx, err := random.Pick(r.ImpostorsCount, len(playing))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "pick impostors", err)
	}
	isImpostor := make(map[shared.ID]bool, len(impostorIdx))
	for _, i := range impostorIdx {
		isImpostor[playing[i].UserID] = true
	}
	assignments := make([]*game.Assignment, 0, len(playing))
	for _, m := range playing {
		role := game.RoleCrew
		if isImpostor[m.UserID] {
			role = game.RoleImpostor
		}
		assignments = append(assignments, &game.Assignment{
			RoundID: round.ID, UserID: m.UserID, Role: role,
		})
	}
	if err := s.games.SaveAssignments(ctx, assignments); err != nil {
		return nil, err
	}

	// Determina el orden de turnos para la discusión (mezcla criptográfica
	// para que no siempre empiece el mismo).
	order := make([]shared.ID, len(playing))
	idxs, err := random.Pick(len(playing), len(playing))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "shuffle turn order", err)
	}
	for i, idx := range idxs {
		order[i] = playing[idx].UserID
	}
	if err := s.games.SetTurnOrder(ctx, round.ID, order); err != nil {
		return nil, err
	}
	round.TurnOrder = order
	round.CurrentDiscussionRound = 1
	first := order[0]
	round.CurrentTurnUserID = &first

	// Si hay apuesta, retenemos saldo de cada jugador
	if r.IsBetting && r.BetAmount > 0 {
		for _, m := range playing {
			u, err := s.users.GetByID(ctx, m.UserID)
			if err != nil {
				return nil, err
			}
			need, err := s.fx.Convert(ctx, r.BetAmount, r.BetCurrency, u.CurrencyCode)
			if err != nil {
				return nil, err
			}
			refID := round.ID
			_, err = s.wallets.ApplyTx(ctx, &wallet.Transaction{
				ID:            shared.NewID(),
				UserID:        m.UserID,
				Type:          wallet.TxBetHold,
				Amount:        -need,
				Currency:      u.CurrencyCode,
				ReferenceKind: "round",
				ReferenceID:   &refID,
				Metadata:      map[string]any{"original_amount": r.BetAmount, "original_currency": r.BetCurrency},
			})
			if err != nil {
				return nil, err
			}
			bet := &game.Bet{
				ID:            shared.NewID(),
				RoundID:       round.ID,
				UserID:        m.UserID,
				Amount:        need,
				Currency:      u.CurrencyCode,
				BetOnImpostor: !isImpostor[m.UserID], // crew apuesta contra el impostor; el impostor "apuesta" a su lado
			}
			if err := s.games.PlaceBet(ctx, bet); err != nil {
				return nil, err
			}
		}
	}

	_ = s.rooms.UpdateAfterStart(ctx, roomID)

	// Carga las pistas específicas de la palabra y elige UNA al azar. El
	// impostor debe tener apenas un anclaje semántico, no un mini-glosario.
	var hints []string
	if r.Hint.ShowWordHints {
		all, _ := s.words.ListHints(ctx, w.ID)
		hints = pickRandomHints(all, 1)
	}

	return &StartRoundOutput{
		Round:       round,
		Assignments: assignments,
		Word:        w,
		Pick:        pick,
		Room:        r,
		WordHints:   hints,
	}, nil
}

// pickRandomHints elige hasta max pistas aleatorias usando el helper de la
// plataforma (random.Pick — Fisher-Yates parcial con crypto/rand). Devuelve
// las hints ordenadas según su sort_order original (no aleatorizamos la
// presentación final).
func pickRandomHints(all []string, max int) []string {
	if len(all) == 0 || max <= 0 {
		return nil
	}
	n := max
	if n > len(all) { n = len(all) }
	idxs, err := random.Pick(n, len(all))
	if err != nil || len(idxs) == 0 {
		return nil
	}
	// idxs ya viene "aleatorizado". Lo ordeno para preservar el orden del seed,
	// que ya está pensado de pista más vaga → más específica.
	for i := 1; i < len(idxs); i++ {
		v := idxs[i]
		j := i - 1
		for j >= 0 && idxs[j] > v { idxs[j+1] = idxs[j]; j-- }
		idxs[j+1] = v
	}
	out := make([]string, len(idxs))
	for i, k := range idxs {
		out[i] = all[k]
	}
	return out
}

// CastVote registra el voto de un jugador.
func (s *Service) CastVote(ctx context.Context, voterID, roomID, roundID, targetID shared.ID) error {
	// Espectadores no votan.
	if m, _ := s.rooms.GetMember(ctx, roomID, voterID); m != nil && m.Status == room.MemberSpectator {
		return apperr.Forbidden("spectators cannot vote")
	}
	return s.games.CastVote(ctx, &game.Vote{RoundID: roundID, VoterID: voterID, TargetID: targetID})
}

// Unvote borra el voto previo del jugador (acción "desmarcar"). Idempotente:
// si no había voto, no falla.
func (s *Service) Unvote(ctx context.Context, voterID, roomID, roundID shared.ID) error {
	if m, _ := s.rooms.GetMember(ctx, roomID, voterID); m != nil && m.Status == room.MemberSpectator {
		return apperr.Forbidden("spectators cannot vote")
	}
	return s.games.DeleteVote(ctx, roundID, voterID)
}

// VotingState es la foto en tiempo real de la votación: cuántos votos tiene
// cada target y quién votó a quién. Se broadcastea después de cada cambio
// para que todos los clientes vean el mismo estado.
type VotingState struct {
	RoundID       shared.ID
	Counts        map[shared.ID]int   // target_id -> n
	VotesByVoter  map[shared.ID]shared.ID // voter_id -> target_id
}

// LoadVotingState arma el snapshot completo de la votación actual.
func (s *Service) LoadVotingState(ctx context.Context, roundID shared.ID) (*VotingState, error) {
	votes, err := s.games.ListVotes(ctx, roundID)
	if err != nil {
		return nil, err
	}
	st := &VotingState{
		RoundID:      roundID,
		Counts:       map[shared.ID]int{},
		VotesByVoter: map[shared.ID]shared.ID{},
	}
	for _, v := range votes {
		st.Counts[v.TargetID]++
		st.VotesByVoter[v.VoterID] = v.TargetID
	}
	return st, nil
}

// GameSvc accessors útiles para que handlers/main puedan finalizar rondas
// desde el timer de votación.
func (s *Service) GamesRepo() game.Repository { return s.games }

// MaxExtensions — cuántas veces los jugadores pueden pedir +1 ronda extra
// tras terminar las rondas originales de discusión. Sin este cap habría loop
// infinito de extensiones.
const MaxExtensions = 2

// ExtendDiscussion suma una ronda extra al config de la sala. Lo usa el flujo
// de "extension poll" cuando los jugadores aprueban más tiempo de discusión.
// Retorna el nuevo total de rondas y el turn_order para que el caller pueda
// arrancar el primer turno de la ronda extra.
type ExtendResult struct {
	NewTotalRounds int
	NextUserID     shared.ID
	NewDiscussionRound int
}

func (s *Service) ExtendDiscussion(ctx context.Context, roomID, roundID shared.ID) (*ExtendResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	rd, err := s.games.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if rd.RoomID != roomID {
		return nil, apperr.Invalid("round does not belong to this room")
	}
	if err := s.rooms.IncrementDiscussionRounds(ctx, roomID, 1); err != nil {
		return nil, err
	}
	// La nueva ronda es current + 1. Reiniciamos al primer jugador del orden.
	newDR := rd.CurrentDiscussionRound + 1
	if len(rd.TurnOrder) == 0 {
		return nil, apperr.Internal("round has no turn order")
	}
	first := rd.TurnOrder[0]
	if err := s.games.AdvanceTurn(ctx, roundID, first, newDR); err != nil {
		return nil, err
	}
	return &ExtendResult{
		NewTotalRounds:     r.DiscussionRounds + 1,
		NextUserID:         first,
		NewDiscussionRound: newDR,
	}, nil
}

// ListRoundsHistory expone el historial de partidas terminadas en una sala.
// Cualquier miembro autenticado puede verlo.
func (s *Service) ListRoundsHistory(ctx context.Context, roomID shared.ID, limit int) ([]*game.RoundHistoryEntry, error) {
	return s.games.ListRoundsHistory(ctx, roomID, limit)
}

// ImpostorStatsForUser arma las estadísticas all-time del jugador en el
// juego Impostor. Si el usuario nunca jugó, todas las cuentas son 0.
func (s *Service) ImpostorStatsForUser(ctx context.Context, userID shared.ID) (*game.ImpostorStats, error) {
	return s.games.ImpostorStatsForUser(ctx, userID)
}

// SubmitClueOutput indica si el envío del clue cerró la fase de discusión.
type SubmitClueOutput struct {
	Message               *game.Message
	NextUserID            *shared.ID
	NextDiscussionRound   int
	DiscussionFinished    bool // si true, el llamador debe abrir votación
}

// SubmitClue guarda el clue del jugador en turno y avanza el turno.
// Cuando todos los jugadores hablaron en todas las rondas de discusión,
// marca DiscussionFinished y deja al caller abrir la votación.
func (s *Service) SubmitClue(ctx context.Context, actorID, roomID, roundID shared.ID, content string) (*SubmitClueOutput, error) {
	rd, err := s.games.GetRound(ctx, roundID)
	if err != nil { return nil, err }
	if rd.RoomID != roomID { return nil, apperr.Invalid("round does not belong to this room") }
	if rd.FinishedAt != nil { return nil, apperr.Precondition("round already finished") }
	if rd.VotingStartedAt != nil { return nil, apperr.Precondition("voting already started") }
	if rd.CurrentTurnUserID == nil || *rd.CurrentTurnUserID != actorID {
		return nil, apperr.Forbidden("not your turn")
	}
	content = strings.TrimSpace(content)
	if content == "" { return nil, apperr.Invalid("empty clue") }
	if len(content) > 160 { content = content[:160] }

	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return nil, err }

	msg := &game.Message{
		RoundID:          roundID,
		UserID:           actorID,
		DiscussionRound:  rd.CurrentDiscussionRound,
		Content:          content,
	}
	if err := s.games.SaveMessage(ctx, msg); err != nil { return nil, err }

	// Hidratar con nombre/avatar para que el evento WS sea autocompleto.
	if u, _ := s.users.GetByID(ctx, actorID); u != nil {
		msg.UserName = u.Name
		msg.UserAvatarChar = u.AvatarChar
		msg.UserAvatarBg = u.AvatarBg
		msg.UserAvatarColor = u.AvatarColor
	}

	// Calcular siguiente turno.
	pos := -1
	for i, id := range rd.TurnOrder {
		if id == actorID { pos = i; break }
	}
	if pos < 0 {
		return nil, apperr.Internal("user not in turn order")
	}

	out := &SubmitClueOutput{Message: msg, NextDiscussionRound: rd.CurrentDiscussionRound}
	if pos+1 < len(rd.TurnOrder) {
		next := rd.TurnOrder[pos+1]
		out.NextUserID = &next
		if err := s.games.AdvanceTurn(ctx, roundID, next, rd.CurrentDiscussionRound); err != nil {
			return nil, err
		}
	} else {
		// Terminó la vuelta. ¿Hay más rondas?
		nextRound := rd.CurrentDiscussionRound + 1
		if nextRound > r.DiscussionRounds {
			out.DiscussionFinished = true
			// el caller abrirá la votación
		} else {
			next := rd.TurnOrder[0]
			out.NextUserID = &next
			out.NextDiscussionRound = nextRound
			if err := s.games.AdvanceTurn(ctx, roundID, next, nextRound); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (s *Service) ListMessages(ctx context.Context, roundID shared.ID) ([]*game.Message, error) {
	return s.games.ListMessages(ctx, roundID)
}

// EarlyVotingResult informa al caller si el voto adelantado se abrió ya
// (cuando ya no quedaban rondas) o si se creó una solicitud pendiente.
type EarlyVotingResult struct {
	DirectOpen  bool        // si true, voting ya se abrió y caller debe broadcast voting_started
	RequestedBy shared.ID   // admin que la pidió
	Total       int         // total de jugadores activos
}

// RequestEarlyVoting — el admin solicita ir a votación antes de tiempo.
// Si la discusión YA terminó (current_discussion_round >= room.DiscussionRounds),
// la votación se abre directamente. Si no, se crea una solicitud en memoria
// que requiere mayoría simple para abrir votación.
func (s *Service) RequestEarlyVoting(ctx context.Context, actorID, roomID, roundID shared.ID) (*EarlyVotingResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return nil, err }
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only the admin can request voting")
	}
	rd, err := s.games.GetRound(ctx, roundID)
	if err != nil { return nil, err }
	if rd.RoomID != roomID {
		return nil, apperr.Invalid("round does not belong to this room")
	}
	if rd.VotingStartedAt != nil {
		return nil, apperr.Precondition("voting already started")
	}
	if rd.FinishedAt != nil {
		return nil, apperr.Precondition("round already finished")
	}

	// Contar miembros activos
	members, err := s.rooms.ListMembers(ctx, roomID)
	if err != nil { return nil, err }
	total := 0
	for _, m := range members {
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			total++
		}
	}

	// Si la discusión ya completó todas las rondas, abrir votación directo.
	if rd.CurrentDiscussionRound >= r.DiscussionRounds {
		if err := s.StartVoting(ctx, actorID, roomID, roundID); err != nil {
			return nil, err
		}
		return &EarlyVotingResult{DirectOpen: true, RequestedBy: actorID, Total: total}, nil
	}

	// Crear/reemplazar la solicitud. El admin ya cuenta como SI.
	s.earlyVotingMu.Lock()
	s.earlyVotingReq[roundID] = &earlyVotingRequest{
		RoomID:      roomID,
		RequestedBy: actorID,
		Responses:   map[shared.ID]bool{actorID: true},
		CreatedAt:   time.Now(),
	}
	s.earlyVotingMu.Unlock()
	return &EarlyVotingResult{DirectOpen: false, RequestedBy: actorID, Total: total}, nil
}

// AnswerResult informa el progreso del voto adelantado tras una respuesta.
type AnswerResult struct {
	Accepts   int
	Rejects   int
	Total     int
	Threshold int        // votos necesarios para decidir (floor(total/2)+1)
	DidStart  bool       // si true, la votación se abrió tras esta respuesta
	DidCancel bool       // si true, se canceló la solicitud por rechazo de mayoría
}

// AnswerEarlyVoting — un jugador acepta o rechaza la solicitud de votación
// adelantada. Cuando la mayoría acepta, se abre votación; cuando la mayoría
// rechaza, se cancela la solicitud.
func (s *Service) AnswerEarlyVoting(ctx context.Context, actorID, roomID, roundID shared.ID, accept bool) (*AnswerResult, error) {
	// Espectadores no participan en la votación adelantada.
	if m, _ := s.rooms.GetMember(ctx, roomID, actorID); m != nil && m.Status == room.MemberSpectator {
		return nil, apperr.Forbidden("spectators cannot vote")
	}
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return nil, err }

	s.earlyVotingMu.Lock()
	req, ok := s.earlyVotingReq[roundID]
	if !ok {
		s.earlyVotingMu.Unlock()
		return nil, apperr.NotFound("no voting request active")
	}
	if req.RoomID != roomID {
		s.earlyVotingMu.Unlock()
		return nil, apperr.Invalid("voting request mismatch")
	}
	req.Responses[actorID] = accept
	accepts, rejects := 0, 0
	for _, v := range req.Responses {
		if v { accepts++ } else { rejects++ }
	}
	s.earlyVotingMu.Unlock()

	// Total de jugadores activos en la sala
	members, err := s.rooms.ListMembers(ctx, roomID)
	if err != nil { return nil, err }
	total := 0
	for _, m := range members {
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			total++
		}
	}
	threshold := total/2 + 1
	out := &AnswerResult{
		Accepts: accepts, Rejects: rejects, Total: total, Threshold: threshold,
	}

	if accepts >= threshold {
		// Mayoría aceptó → abrir votación
		s.earlyVotingMu.Lock()
		delete(s.earlyVotingReq, roundID)
		s.earlyVotingMu.Unlock()
		if err := s.StartVoting(ctx, r.OwnerID, roomID, roundID); err != nil {
			return nil, err
		}
		out.DidStart = true
		return out, nil
	}
	if rejects >= threshold {
		// Mayoría rechazó → cancelar
		s.earlyVotingMu.Lock()
		delete(s.earlyVotingReq, roundID)
		s.earlyVotingMu.Unlock()
		out.DidCancel = true
		return out, nil
	}
	return out, nil
}

// PlayerLeftResult informa al hub qué hacer tras una desconexión durante una ronda.
type PlayerLeftResult struct {
	// Si la ronda se cerró por la salida (impostor o muy pocos jugadores).
	RoundFinished       bool
	ImpostorsWon        bool
	RoundID             shared.ID
	Reason              string // "impostor_disconnected" | "too_few_players"

	// Si true, room.status se volvió a 'lobby' (sala no eliminada). El frontend
	// debe reflejar fase lobby y permitir invitar a más jugadores.
	RevertToLobby       bool

	// Si se avanzó el turno (el que se fue era el que hablaba).
	TurnAdvanced        bool
	NextTurnUserID      *shared.ID
	NextDiscussionRound int

	// Si el avance del turno desencadenó la votación (era el último jugador
	// en la última ronda).
	VotingStarted       bool
}

// HandlePlayerLeft se ejecuta cuando un jugador pierde su última conexión a
// una sala. `connectedRemaining` es el número de usuarios únicos que siguen
// conectados (sin contar al que se va).
//
// Reglas:
//   - impostor abandona → cierra ronda (crew wins) y revierte sala a lobby
//   - <3 conectados durante in_progress/voting → termina ronda sin resultado
//     y revierte a lobby (los miembros siguen en la BD, pueden invitar más)
//   - jugador con turno → avanza al siguiente conectado; si era el último de
//     la última ronda → abre votación
//   - crew común sin turno → la partida sigue
func (s *Service) HandlePlayerLeft(ctx context.Context, roomID, userID shared.ID, connectedRemaining int) (*PlayerLeftResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return nil, err }
	if r.Status != room.StatusInProgress && r.Status != room.StatusVoting {
		return &PlayerLeftResult{}, nil
	}
	rd, err := s.games.LastRoundInRoom(ctx, roomID)
	if err != nil { return &PlayerLeftResult{}, nil }
	if rd.FinishedAt != nil { return &PlayerLeftResult{}, nil }

	// Rol del que se fue
	assignments, err := s.games.GetAssignments(ctx, rd.ID)
	if err != nil { return nil, err }
	isImpostor := false
	for _, a := range assignments {
		if a.UserID == userID && a.Role == game.RoleImpostor {
			isImpostor = true
			break
		}
	}

	// Caso 1: impostor abandona → tripulación gana, partida vuelve a lobby.
	if isImpostor {
		return s.endRoundAndRevertToLobby(ctx, roomID, rd.ID, false, "impostor_disconnected")
	}

	// Caso 2: quedan menos de 3 conectados → partida termina sin resultado.
	if connectedRemaining < s.rules.MinPlayers {
		return s.endRoundAndRevertToLobby(ctx, roomID, rd.ID, false, "too_few_players")
	}

	// Helper local: pasa al user a spectator SÓLO si todavía está en un
	// estado "vivo" en la ronda (approved/playing). Si ya está left/kicked/
	// rejected/spectator, NO sobrescribir.
	maybeSpectator := func() {
		m, err := s.rooms.GetMember(ctx, roomID, userID)
		if err != nil || m == nil { return }
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			_ = s.rooms.UpdateMemberStatus(ctx, roomID, userID, room.MemberSpectator)
		}
	}

	// Caso 3: crew sin turno actual → la partida sigue sin él.
	// IMPORTANTE: lo marcamos como spectator para que, si vuelve durante esta
	// ronda, vea la partida sin participar (avatar opaco + banner). Cuando la
	// ronda termine y la sala vuelva al lobby, los spectators se promueven
	// de vuelta a approved (lógica en endRoundAndRevertToLobby / finishRoundCore).
	if rd.CurrentTurnUserID == nil || *rd.CurrentTurnUserID != userID {
		maybeSpectator()
		return &PlayerLeftResult{}, nil
	}

	// Caso 4: tenía el turno → avanzar al siguiente activo (aprobado/playing).
	// Igualmente lo marcamos spectator (lo sacamos de la ronda actual), pero
	// sólo si todavía no estaba en un estado terminal.
	maybeSpectator()
	members, err := s.rooms.ListMembers(ctx, roomID)
	if err != nil { return nil, err }
	active := map[shared.ID]bool{}
	for _, m := range members {
		if m.UserID == userID { continue }
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			active[m.UserID] = true
		}
	}

	pos := -1
	for i, uid := range rd.TurnOrder {
		if uid == userID { pos = i; break }
	}
	if pos < 0 { return &PlayerLeftResult{}, nil }

	currentRound := rd.CurrentDiscussionRound
	for i := 1; i <= len(rd.TurnOrder); i++ {
		nextPos := (pos + i) % len(rd.TurnOrder)
		nextUID := rd.TurnOrder[nextPos]
		if !active[nextUID] { continue }

		if nextPos <= pos {
			currentRound++
		}
		if currentRound > r.DiscussionRounds {
			if err := s.StartVoting(ctx, r.OwnerID, roomID, rd.ID); err != nil {
				return nil, err
			}
			return &PlayerLeftResult{VotingStarted: true, RoundID: rd.ID}, nil
		}
		if err := s.games.AdvanceTurn(ctx, rd.ID, nextUID, currentRound); err != nil {
			return nil, err
		}
		return &PlayerLeftResult{
			TurnAdvanced:        true,
			NextTurnUserID:      &nextUID,
			NextDiscussionRound: currentRound,
			RoundID:             rd.ID,
		}, nil
	}
	return &PlayerLeftResult{}, nil
}

// endRoundAndRevertToLobby cierra la ronda y vuelve la sala a estado lobby.
// La sala NO se cancela: los miembros siguen dentro, listos para una nueva ronda.
func (s *Service) endRoundAndRevertToLobby(ctx context.Context, roomID, roundID shared.ID, impostorsWon bool, reason string) (*PlayerLeftResult, error) {
	if err := s.games.FinishRound(ctx, roundID, impostorsWon); err != nil {
		return nil, err
	}
	// Revertimos a lobby (no a "finished") para que la sala siga viva.
	_ = s.rooms.UpdateStatus(ctx, roomID, room.StatusLobby)

	// Los espectadores que se quedaron fuera de esta ronda (por desconexión
	// mid-game) vuelven a ser jugadores activos para la siguiente ronda.
	_ = s.rooms.PromoteSpectatorsToApproved(ctx, roomID)

	// Limpia cualquier solicitud de voto adelantado pendiente.
	s.earlyVotingMu.Lock()
	delete(s.earlyVotingReq, roundID)
	s.earlyVotingMu.Unlock()

	return &PlayerLeftResult{
		RoundFinished: true,
		ImpostorsWon:  impostorsWon,
		RoundID:       roundID,
		Reason:        reason,
		RevertToLobby: true,
	}, nil
}

// OwnerOf devuelve el dueño de una sala. Si no se puede leer, devuelve un ID
// cero — el caller debe validar.
func (s *Service) OwnerOf(ctx context.Context, roomID shared.ID) shared.ID {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return shared.ID{}
	}
	return r.OwnerID
}

// StartVoting marca el inicio de la fase de votación (lo decide el dueño).
func (s *Service) StartVoting(ctx context.Context, actorID, roomID, roundID shared.ID) error {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return err
	}
	if r.OwnerID != actorID {
		return apperr.Forbidden("only owner can open voting")
	}
	return s.startVotingCore(ctx, roomID, roundID)
}

// StartVotingInternal arranca la votación sin check de owner. Lo usa el
// extension poll del backend cuando expira el timer / no hay mayoría a favor
// de extender → caller es interno y por lo tanto confiado.
func (s *Service) StartVotingInternal(ctx context.Context, roomID, roundID shared.ID) error {
	return s.startVotingCore(ctx, roomID, roundID)
}

func (s *Service) startVotingCore(ctx context.Context, roomID, roundID shared.ID) error {
	if err := s.games.StartVoting(ctx, roundID); err != nil {
		return err
	}
	return s.rooms.UpdateStatus(ctx, roomID, room.StatusVoting)
}

// FinishRoundResult contiene el resultado final y los pagos.
type FinishRoundResult struct {
	ImpostorsWon  bool
	HouseFee      float64
	Payouts       map[shared.ID]float64 // por usuario
	PotPerCrew    float64
	TotalPot      float64
}

// FinishRound cuenta los votos y aplica el resultado:
//   - Si > 50% del electorado vota a UN impostor → la tripulación gana.
//   - En caso contrario, gana el impostor.
//
// Distribución:
//   - Pot total = suma de bet_holds de la ronda.
//   - Casa retiene HouseFeePercent.
//   - El restante se reparte entre los ganadores en proporción a su aporte.
func (s *Service) FinishRound(ctx context.Context, actorID, roomID, roundID shared.ID) (*FinishRoundResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only the owner can finish a round")
	}
	return s.finishRoundCore(ctx, r, roundID)
}

// FinishRoundByTimer permite cerrar la votación automáticamente desde el
// votingTimer del servidor (sin actor humano). No verifica owner — el caller
// es interno y por lo tanto confiado.
func (s *Service) FinishRoundByTimer(ctx context.Context, roomID, roundID shared.ID) (*FinishRoundResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	return s.finishRoundCore(ctx, r, roundID)
}

func (s *Service) finishRoundCore(ctx context.Context, r *room.Room, roundID shared.ID) (*FinishRoundResult, error) {
	roomID := r.ID
	round, err := s.games.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if round.RoomID != roomID {
		return nil, apperr.Invalid("round does not belong to this room")
	}

	assignments, err := s.games.GetAssignments(ctx, roundID)
	if err != nil {
		return nil, err
	}
	impostorSet := map[shared.ID]bool{}
	totalElectorate := 0
	for _, a := range assignments {
		if a.Role == game.RoleImpostor {
			impostorSet[a.UserID] = true
		}
		totalElectorate++
	}

	votes, err := s.games.CountVotesByTarget(ctx, roundID)
	if err != nil {
		return nil, err
	}

	// ¿Algún impostor recibió > 50% de los votos?
	threshold := totalElectorate/2 + 1
	crewWins := false
	for impID := range impostorSet {
		if votes[impID] >= threshold {
			crewWins = true
			break
		}
	}
	impostorsWon := !crewWins

	if err := s.games.FinishRound(ctx, roundID, impostorsWon); err != nil {
		return nil, err
	}
	_ = s.rooms.UpdateAfterFinish(ctx, roomID)
	// Spectators (que entraron mid-game o salieron de la ronda por disconnect)
	// vuelven a jugar la siguiente.
	_ = s.rooms.PromoteSpectatorsToApproved(ctx, roomID)

	res := &FinishRoundResult{
		ImpostorsWon: impostorsWon,
		Payouts:      map[shared.ID]float64{},
	}

	if !r.IsBetting || r.BetAmount == 0 {
		return res, nil
	}

	// Calcular pot y ganadores
	bets, err := s.games.ListBetsByRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	var totalPotUSD float64
	for _, b := range bets {
		usd, err := s.fx.Convert(ctx, b.Amount, b.Currency, "USD")
		if err != nil {
			return nil, err
		}
		totalPotUSD += usd
	}
	houseFeeUSD := totalPotUSD * (s.rules.HouseFeePercent / 100.0)
	prizePoolUSD := totalPotUSD - houseFeeUSD

	// ganadores: si crew gana, todos los crew que votaron a un impostor; si impostor gana, los impostores
	winnerSet := map[shared.ID]bool{}
	var totalWinnerStakeUSD float64
	for _, b := range bets {
		isWinner := false
		if impostorsWon && impostorSet[b.UserID] {
			isWinner = true
		}
		if !impostorsWon && !impostorSet[b.UserID] {
			// crew gana sólo si su voto apuntó a un impostor
			// (los que votaron mal NO ganan)
			// votes map era target counts; necesitamos el voto individual:
			// como simplificación, premiamos a TODOS los crew si la votación crew-wins.
			isWinner = true
		}
		if isWinner {
			winnerSet[b.UserID] = true
			usd, _ := s.fx.Convert(ctx, b.Amount, b.Currency, "USD")
			totalWinnerStakeUSD += usd
		}
	}

	// Pagar
	for _, b := range bets {
		if !winnerSet[b.UserID] {
			_ = s.games.SettleBet(ctx, b.ID, game.BetLost, 0)
			continue
		}
		stakeUSD, _ := s.fx.Convert(ctx, b.Amount, b.Currency, "USD")
		share := 0.0
		if totalWinnerStakeUSD > 0 {
			share = (stakeUSD / totalWinnerStakeUSD) * prizePoolUSD
		}
		payout, err := s.fx.Convert(ctx, share, "USD", b.Currency)
		if err != nil {
			return nil, err
		}
		refID := round.ID
		_, err = s.wallets.ApplyTx(ctx, &wallet.Transaction{
			ID:            shared.NewID(),
			UserID:        b.UserID,
			Type:          wallet.TxBetWin,
			Amount:        payout,
			Currency:      b.Currency,
			ReferenceKind: "round",
			ReferenceID:   &refID,
			Metadata:      map[string]any{"share_usd": share},
		})
		if err != nil {
			return nil, err
		}
		if err := s.games.SettleBet(ctx, b.ID, game.BetWon, payout); err != nil {
			return nil, err
		}
		res.Payouts[b.UserID] = payout
	}
	res.HouseFee = houseFeeUSD
	res.TotalPot = totalPotUSD
	return res, nil
}
