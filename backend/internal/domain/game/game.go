package game

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type RoleInRound string

const (
	RoleCrew     RoleInRound = "crew"
	RoleImpostor RoleInRound = "impostor"
)

type Round struct {
	ID                       shared.ID
	RoomID                   shared.ID
	RoundNumber              int
	CategoryID               shared.ID
	SubcategoryID            shared.ID
	WordID                   shared.ID
	StartedAt                time.Time
	VotingStartedAt          *time.Time
	FinishedAt               *time.Time
	ImpostorsWon             *bool

	// Turnos de discusión
	CurrentTurnUserID        *shared.ID
	CurrentDiscussionRound   int        // 0 antes de empezar, 1..N durante la discusión
	TurnOrder                []shared.ID // orden fijo de jugadores para la discusión
}

// Message es una "pista" o palabra que dice un jugador en su turno.
type Message struct {
	ID               shared.ID
	RoundID          shared.ID
	UserID           shared.ID
	DiscussionRound  int
	Content          string
	CreatedAt        time.Time

	// Datos hidratados vía JOIN para que el frontend pueda renderizar
	// el chat sin pedir el perfil de cada autor.
	UserName         string
	UserAvatarChar   string
	UserAvatarBg     string
	UserAvatarColor  string
}

type Assignment struct {
	RoundID shared.ID
	UserID  shared.ID
	Role    RoleInRound
}

type Vote struct {
	RoundID  shared.ID
	VoterID  shared.ID
	TargetID shared.ID
	VotedAt  time.Time
}

// ImpostorSummary describe a UN impostor de una ronda histórica.
type ImpostorSummary struct {
	UserID      shared.ID
	UserName    string
	AvatarChar  string
	AvatarBg    string
	AvatarColor string
}

// RoundHistoryEntry — resumen de una ronda finalizada, listo para mostrar en
// la sección "historial de partidas" de la sala. Hidrata nombres para que el
// frontend no tenga que cruzar referencias.
type RoundHistoryEntry struct {
	RoundID       shared.ID
	RoundNumber   int
	FinishedAt    time.Time
	ImpostorsWon  bool
	Word          string
	CategoryName  string
	Impostors     []ImpostorSummary
}

// ImpostorStats — métricas all-time del juego "Impostor" para un usuario.
// Sólo cuenta rondas finalizadas (finished_at IS NOT NULL).
type ImpostorStats struct {
	// Total de rondas jugadas (asignaciones del user en rondas terminadas).
	RoundsPlayed int
	// Veces que el user fue impostor.
	TimesImpostor int
	// Rondas en que el user fue impostor Y los impostores ganaron.
	ImpostorWins int
	// Rondas en que el user fue crew Y la tripulación ganó.
	CrewWins int
	// joined_at (joined a Impostor por primera vez) — se usa como "miembro desde".
	FirstPlayedAt *time.Time
	LastPlayedAt  *time.Time
}

type BetOutcome string

const (
	BetPending  BetOutcome = "pending"
	BetWon      BetOutcome = "won"
	BetLost     BetOutcome = "lost"
	BetRefunded BetOutcome = "refunded"
)

type Bet struct {
	ID            shared.ID
	RoundID       shared.ID
	UserID        shared.ID
	Amount        float64
	Currency      string
	BetOnImpostor bool
	Outcome       BetOutcome
	Payout        float64
	PlacedAt      time.Time
	SettledAt     *time.Time
}

type Repository interface {
	CreateRound(ctx context.Context, r *Round) error
	GetRound(ctx context.Context, id shared.ID) (*Round, error)
	StartVoting(ctx context.Context, roundID shared.ID) error
	FinishRound(ctx context.Context, roundID shared.ID, impostorsWon bool) error
	NextRoundNumber(ctx context.Context, roomID shared.ID) (int, error)
	LastRoundInRoom(ctx context.Context, roomID shared.ID) (*Round, error)

	// Turnos de discusión
	SetTurnOrder(ctx context.Context, roundID shared.ID, order []shared.ID) error
	AdvanceTurn(ctx context.Context, roundID shared.ID, nextUserID shared.ID, nextDiscussionRound int) error

	// Mensajes / pistas del chat
	SaveMessage(ctx context.Context, m *Message) error
	ListMessages(ctx context.Context, roundID shared.ID) ([]*Message, error)

	SaveAssignments(ctx context.Context, assignments []*Assignment) error
	GetAssignments(ctx context.Context, roundID shared.ID) ([]*Assignment, error)

	CastVote(ctx context.Context, v *Vote) error
	CountVotesByTarget(ctx context.Context, roundID shared.ID) (map[shared.ID]int, error)
	// ListVotes devuelve los votos crudos de la ronda — necesario para que el
	// frontend muestre quién votó a quién en tiempo real.
	ListVotes(ctx context.Context, roundID shared.ID) ([]*Vote, error)
	// DeleteVote borra el voto del jugador (acción "desmarcar"). Idempotente.
	DeleteVote(ctx context.Context, roundID, voterID shared.ID) error
	// ListRoundsHistory devuelve el resumen de rondas finalizadas en una sala
	// para mostrar el historial: número, palabra, impostor(es), ganador, etc.
	ListRoundsHistory(ctx context.Context, roomID shared.ID, limit int) ([]*RoundHistoryEntry, error)
	// ImpostorStatsForUser calcula estadísticas all-time del jugador en Impostor.
	ImpostorStatsForUser(ctx context.Context, userID shared.ID) (*ImpostorStats, error)

	PlaceBet(ctx context.Context, b *Bet) error
	ListBetsByRound(ctx context.Context, roundID shared.ID) ([]*Bet, error)
	SettleBet(ctx context.Context, betID shared.ID, outcome BetOutcome, payout float64) error
}
