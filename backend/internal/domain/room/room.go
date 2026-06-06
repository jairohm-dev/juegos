package room

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
)

type PrivateMode string

const (
	PrivateModeApproval PrivateMode = "approval"
	PrivateModePin      PrivateMode = "pin"
)

type Status string

const (
	StatusLobby      Status = "lobby"
	StatusStarting   Status = "starting"
	StatusInProgress Status = "in_progress"
	StatusVoting     Status = "voting"
	StatusFinished   Status = "finished"
	StatusCancelled  Status = "cancelled"
)

type MemberStatus string

const (
	MemberPending   MemberStatus = "pending"
	MemberApproved  MemberStatus = "approved"
	MemberRejected  MemberStatus = "rejected"
	MemberKicked    MemberStatus = "kicked"
	MemberLeft      MemberStatus = "left"
	MemberPlaying   MemberStatus = "playing"
	// Espectadores: presentes en la sala pero no juegan. Pueden leer chat,
	// no pueden enviar pistas ni votar. Se promueven a 'approved' al volver
	// la sala a estado lobby (o por acción del admin).
	MemberSpectator MemberStatus = "spectator"
)

type HintConfig struct {
	ShowCategory    bool
	ShowFirstLetter bool
	ShowLetterCount bool
	// ShowWordHints — cuando está activo, el backend elige 2-3 pistas
	// específicas de la palabra (de la tabla word_hints) y las muestra al
	// impostor. Hace partidas mucho más jugables que sólo "categoría: animales".
	ShowWordHints   bool
}

type Room struct {
	ID                shared.ID
	Code              string
	OwnerID           shared.ID  // admin actual (puede cambiar por transferencia)
	OriginalOwnerID   shared.ID  // creador de la sala (nunca cambia)
	Name              string
	Status            Status
	MaxPlayers        int
	ImpostorsCount    int
	DiscussionRounds  int  // cuántas "vueltas" de chat antes de votar (1..5)
	Hint              HintConfig
	Visibility        Visibility
	PrivateMode       *PrivateMode
	PinHash           *string
	InviteLinkToken   string
	IsBetting         bool
	BetAmount         float64
	BetCurrency       string
	CategoryIDs       []shared.ID
	CreatedAt         time.Time
	UpdatedAt         time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
}

type Member struct {
	ID         shared.ID
	RoomID     shared.ID
	UserID     shared.ID
	Status     MemberStatus
	JoinedAt   time.Time
	ApprovedAt *time.Time
	LeftAt     *time.Time

	// Datos del usuario incluidos vía JOIN para que el frontend pueda
	// renderizar el avatar sin hacer N peticiones extras.
	UserName        string
	UserAvatarChar  string
	UserAvatarBg    string
	UserAvatarColor string
}

type Repository interface {
	Create(ctx context.Context, r *Room) error
	GetByID(ctx context.Context, id shared.ID) (*Room, error)
	GetByCode(ctx context.Context, code string) (*Room, error)
	GetByInviteToken(ctx context.Context, token string) (*Room, error)
	UpdateStatus(ctx context.Context, id shared.ID, status Status) error
	UpdateAfterStart(ctx context.Context, id shared.ID) error
	UpdateAfterFinish(ctx context.Context, id shared.ID) error
	TransferOwnership(ctx context.Context, id, newOwnerID shared.ID) error
	// UpdateConfig persiste cambios de configuración de una sala existente.
	// Se asume que el caller ya validó owner/estado. Si CategoryIDs != nil,
	// reemplaza por completo las categorías asociadas.
	UpdateConfig(ctx context.Context, r *Room) error
	ListPublicLobbies(ctx context.Context, limit, offset int) ([]*Room, error)

	AddMember(ctx context.Context, m *Member) error
	GetMember(ctx context.Context, roomID, userID shared.ID) (*Member, error)
	UpdateMemberStatus(ctx context.Context, roomID, userID shared.ID, status MemberStatus) error
	ListMembers(ctx context.Context, roomID shared.ID) ([]*Member, error)
	CountActiveMembers(ctx context.Context, roomID shared.ID) (int, error)
	// CountPresentMembers cuenta visible-in-room: approved/playing/spectator.
	// Para mostrar el "3/8" en la lista pública. NO usar para validar cupo.
	CountPresentMembers(ctx context.Context, roomID shared.ID) (int, error)
	// IncrementDiscussionRounds suma delta al campo discussion_rounds de la sala.
	// Usado cuando los jugadores aprueban una "extensión" tras la última ronda.
	IncrementDiscussionRounds(ctx context.Context, roomID shared.ID, delta int) error
	// PromoteSpectatorsToApproved — cuando la sala vuelve al lobby tras una
	// ronda, los espectadores (que se desconectaron mid-game y se quedaron
	// fuera de la ronda) vuelven a la categoría de jugadores activos para que
	// puedan participar en la siguiente. Idempotente.
	PromoteSpectatorsToApproved(ctx context.Context, roomID shared.ID) error
	// ListActiveRoomsForUser devuelve los room IDs donde el usuario está activo.
	ListActiveRoomsForUser(ctx context.Context, userID shared.ID) ([]shared.ID, error)
}
