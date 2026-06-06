// Package tutti — dominio del juego "Tutti Frutti" / STOP.
//
// Reglas del juego:
//   - El admin crea una sala con N categorías (default: País, Nombre, Color, Fruta).
//   - Cada ronda se elige una letra (aleatoria o manual según config de la sala).
//   - Los jugadores escriben en cada categoría una palabra que empiece con esa letra.
//   - Cualquier jugador puede pulsar STOP cuando termina sus respuestas.
//   - Al STOP, se entra a fase de voto: todos votan cada respuesta (default OK).
//     Si la mayoría desaprueba, la respuesta vale 0 puntos.
//   - Scoring por respuesta aprobada:
//       · única (nadie más respondió igual): 10 puntos
//       · compartida: 5 puntos
//       · vacía / desaprobada: 0 puntos
//   - Tras N rondas, se cierra la partida y se muestra el podio.
package tutti

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

// Status enum (espejo del CHECK del schema).
type Status string

const (
	StatusLobby     Status = "lobby"
	StatusPlaying   Status = "playing"
	StatusVoting    Status = "voting"
	StatusResults   Status = "results"
	StatusFinished  Status = "finished"
	StatusCancelled Status = "cancelled"
)

// MemberStatus enum.
type MemberStatus string

const (
	MemberApproved  MemberStatus = "approved"
	MemberPlaying   MemberStatus = "playing"
	MemberLeft      MemberStatus = "left"
	MemberKicked    MemberStatus = "kicked"
	MemberSpectator MemberStatus = "spectator"
	MemberPending   MemberStatus = "pending"  // sala privada modo aprobación
	MemberRejected  MemberStatus = "rejected" // admin rechazó al pendiente
)

// PrivateMode — cómo se controla el ingreso a una sala privada.
//
//   - "pin"      → al unirse el usuario tipea un PIN compartido por el admin.
//   - "approval" → el usuario entra como `pending` y el admin lo acepta/rechaza.
//
// Sólo aplica si Visibility = private. En public, este campo se ignora.
type PrivateMode string

const (
	PrivateModePin      PrivateMode = "pin"
	PrivateModeApproval PrivateMode = "approval"
)

// LetterMode controla cómo se elige la letra de cada ronda.
type LetterMode string

const (
	LetterModeRandom LetterMode = "random"
	LetterModeManual LetterMode = "manual"
)

type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
)

type Room struct {
	ID                shared.ID
	Code              string
	OwnerID           shared.ID
	OriginalOwnerID   shared.ID
	Name              string
	Status            Status
	MaxPlayers        int
	TotalRounds       int
	CurrentRound      int
	LetterMode        LetterMode
	Categories        []string
	Visibility        Visibility
	// Sólo se respeta cuando Visibility == private. nil → modo "sin restricción"
	// (sólo necesitan el code).
	PrivateMode       *PrivateMode
	// Hash Argon2id del pin (sólo si PrivateMode = pin). Nunca se exporta.
	PinHash           *string
	InviteLinkToken   string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Member struct {
	RoomID    shared.ID
	UserID    shared.ID
	Status    MemberStatus
	Score     int
	JoinedAt  time.Time
	LeftAt    *time.Time
	// Hidratado por JOIN con users.
	UserName        string
	UserAvatarChar  string
	UserAvatarBg    string
	UserAvatarColor string
}

type Round struct {
	ID           shared.ID
	RoomID       shared.ID
	RoundNumber  int
	Letter       string
	StartedAt    time.Time
	StoppedAt    *time.Time
	StoppedBy    *shared.ID
	FinishedAt   *time.Time
}

type Answer struct {
	ID         shared.ID
	RoundID    shared.ID
	UserID     shared.ID
	Category   string
	Text       string
	Points     int
	SubmittedAt time.Time
}

type Vote struct {
	AnswerID  shared.ID
	VoterID   shared.ID
	Approved  bool
}

type Repository interface {
	// Salas
	CreateRoom(ctx context.Context, r *Room) error
	GetRoom(ctx context.Context, id shared.ID) (*Room, error)
	GetRoomByCode(ctx context.Context, code string) (*Room, error)
	UpdateRoomStatus(ctx context.Context, roomID shared.ID, status Status) error
	UpdateRoomConfig(ctx context.Context, r *Room) error
	UpdateCurrentRound(ctx context.Context, roomID shared.ID, n int) error
	TransferOwnership(ctx context.Context, roomID, newOwnerID shared.ID) error
	ListPublicRooms(ctx context.Context, limit, offset int) ([]*Room, error)

	// Miembros
	AddMember(ctx context.Context, m *Member) error
	GetMember(ctx context.Context, roomID, userID shared.ID) (*Member, error)
	ListMembers(ctx context.Context, roomID shared.ID) ([]*Member, error)
	CountActiveMembers(ctx context.Context, roomID shared.ID) (int, error)
	UpdateMemberStatus(ctx context.Context, roomID, userID shared.ID, status MemberStatus) error
	AddPointsToMember(ctx context.Context, roomID, userID shared.ID, delta int) error
	ResetMemberScores(ctx context.Context, roomID shared.ID) error

	// Rondas
	CreateRound(ctx context.Context, r *Round) error
	GetRound(ctx context.Context, id shared.ID) (*Round, error)
	GetCurrentRound(ctx context.Context, roomID shared.ID) (*Round, error)
	SetRoundStopped(ctx context.Context, roundID, stoppedBy shared.ID) error
	SetRoundFinished(ctx context.Context, roundID shared.ID) error

	// Respuestas
	UpsertAnswer(ctx context.Context, a *Answer) error
	ListRoundAnswers(ctx context.Context, roundID shared.ID) ([]*Answer, error)
	SetAnswerPoints(ctx context.Context, answerID shared.ID, points int) error

	// Votos
	UpsertVote(ctx context.Context, v *Vote) error
	ListRoundVotes(ctx context.Context, roundID shared.ID) ([]*Vote, error)
}
