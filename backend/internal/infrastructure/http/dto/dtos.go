package dto

import "time"

// ============ AUTH ============

type RegisterRequest struct {
	Name         string `json:"name"          validate:"required,min=2,max=80"`
	Email        string `json:"email"         validate:"required,email"`
	Password     string `json:"password"      validate:"required,min=8,max=128"`
	BirthDate    string `json:"birth_date"    validate:"required"`  // YYYY-MM-DD
	CountryCode  string `json:"country_code"  validate:"required,len=2"`
	CurrencyCode string `json:"currency_code" validate:"required,len=3"`
	AvatarURL    string `json:"avatar_url"    validate:"omitempty"`
	AvatarChar   string `json:"avatar_char"   validate:"omitempty,oneof=blob round ghost bean robot cat fox bunny alien"`
	AvatarBg     string `json:"avatar_bg"     validate:"omitempty,len=7"`
	AvatarColor  string `json:"avatar_color"  validate:"omitempty,len=7"`
	LangCode     string `json:"lang_code"     validate:"omitempty,len=2"`
}

type LoginRequest struct {
	Email       string `json:"email"       validate:"required,email"`
	Password    string `json:"password"    validate:"required"`
	Platform    string `json:"platform"    validate:"required,oneof=web ios android desktop other"`
	DeviceName  string `json:"device_name" validate:"omitempty,max=120"`
	Fingerprint string `json:"fingerprint" validate:"omitempty,max=128"`
}

type TokenResponse struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// ============ USER ============

type UserResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	BirthDate    string    `json:"birth_date"`
	CountryCode  string    `json:"country_code"`
	CurrencyCode string    `json:"currency_code"`
	AvatarURL    string    `json:"avatar_url"`
	AvatarChar   string    `json:"avatar_char"`
	AvatarBg     string    `json:"avatar_bg"`
	AvatarColor  string    `json:"avatar_color"`
	LangCode     string    `json:"lang_code"`
	Balance      float64   `json:"balance"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type UpdateProfileRequest struct {
	Name         *string `json:"name"          validate:"omitempty,min=2,max=80"`
	CountryCode  *string `json:"country_code"  validate:"omitempty,len=2"`
	CurrencyCode *string `json:"currency_code" validate:"omitempty,len=3"`
	AvatarURL    *string `json:"avatar_url"    validate:"omitempty"`
	AvatarChar   *string `json:"avatar_char"   validate:"omitempty,oneof=blob round ghost bean robot cat fox bunny alien"`
	AvatarBg     *string `json:"avatar_bg"     validate:"omitempty,len=7"`
	AvatarColor  *string `json:"avatar_color"  validate:"omitempty,len=7"`
	LangCode     *string `json:"lang_code"     validate:"omitempty,len=2"`
}

type DeviceResponse struct {
	ID            string     `json:"id"`
	Platform      string     `json:"platform"`
	DeviceName    string     `json:"device_name"`
	IPAddress     string     `json:"ip_address"`
	LocationLabel string     `json:"location_label"`
	FirstSeenAt   time.Time  `json:"first_seen_at"`
	LastSeenAt    time.Time  `json:"last_seen_at"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
}

// ============ CATEGORY ============

type CategoryResponse struct {
	ID            string                 `json:"id"`
	Slug          string                 `json:"slug"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	ImageURL      string                 `json:"image_url"`
	Subcategories []SubcategoryResponse  `json:"subcategories,omitempty"`
}

type SubcategoryResponse struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ImageURL    string `json:"image_url"`
}

// ============ ROOM ============

type CreateRoomRequest struct {
	Name                string   `json:"name"                 validate:"required,min=2,max=80"`
	MaxPlayers          int      `json:"max_players"          validate:"required,min=3,max=25"`
	ImpostorsCount      int      `json:"impostors_count"      validate:"required,min=1,max=2"`
	DiscussionRounds    int      `json:"discussion_rounds"    validate:"omitempty,min=1,max=5"`
	HintShowCategory    bool     `json:"hint_show_category"`
	HintShowFirstLetter bool     `json:"hint_show_first_letter"`
	HintShowLetterCount bool     `json:"hint_show_letter_count"`
	HintShowWordHints   bool     `json:"hint_show_word_hints"`
	Visibility          string   `json:"visibility"           validate:"omitempty,oneof=public private"`
	PrivateMode         string   `json:"private_mode"         validate:"omitempty,oneof=approval pin"`
	Pin                 string   `json:"pin"                  validate:"omitempty,min=4,max=8"`
	IsBetting           bool     `json:"is_betting"`
	BetAmount           float64  `json:"bet_amount"           validate:"omitempty,min=0,max=1000"`
	BetCurrency         string   `json:"bet_currency"         validate:"omitempty,len=3"`
	CategoryIDs         []string `json:"category_ids"         validate:"required,min=1,dive,uuid4"`
}

type RoomResponse struct {
	ID                string            `json:"id"`
	Code              string            `json:"code"`
	OwnerID           string            `json:"owner_id"`
	// Datos del dueño actual (denormalizados para que la home lo muestre
	// sin tener que hacer un fetch extra por sala).
	OwnerName         string            `json:"owner_name,omitempty"`
	OwnerAvatarChar   string            `json:"owner_avatar_char,omitempty"`
	OwnerAvatarBg     string            `json:"owner_avatar_bg,omitempty"`
	OwnerAvatarColor  string            `json:"owner_avatar_color,omitempty"`
	Name              string            `json:"name"`
	Status            string            `json:"status"`
	MaxPlayers        int               `json:"max_players"`
	ImpostorsCount    int               `json:"impostors_count"`
	DiscussionRounds  int               `json:"discussion_rounds"`
	Hint            HintConfigDTO     `json:"hint"`
	Visibility      string            `json:"visibility"`
	PrivateMode     *string           `json:"private_mode,omitempty"`
	IsBetting       bool              `json:"is_betting"`
	BetAmount       float64           `json:"bet_amount"`
	BetCurrency     string            `json:"bet_currency"`
	InviteLink      string            `json:"invite_link"`
	JoinURL         string            `json:"join_url"`
	CategoryIDs     []string          `json:"category_ids"`
	// Nombres de categorías (resueltos en backend) para que el cliente no
	// tenga que cruzar referencias con el catálogo.
	CategoryNames   []string          `json:"category_names,omitempty"`
	// Conteo en vivo de miembros activos (approved/playing/spectator) para
	// mostrar "3/8" reales en la lista pública. `Members` sigue para detalle.
	MembersCount    int               `json:"members_count"`
	Members         []MemberDTO       `json:"members,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
}

type HintConfigDTO struct {
	ShowCategory    bool `json:"show_category"`
	ShowFirstLetter bool `json:"show_first_letter"`
	ShowLetterCount bool `json:"show_letter_count"`
	ShowWordHints   bool `json:"show_word_hints"`
}

type MemberDTO struct {
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	AvatarChar  string     `json:"avatar_char"`
	AvatarBg    string     `json:"avatar_bg"`
	AvatarColor string     `json:"avatar_color"`
	Status      string     `json:"status"`
	JoinedAt    time.Time  `json:"joined_at"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
}

type UpdateRoomRequest struct {
	Name                *string  `json:"name"                 validate:"omitempty,min=2,max=80"`
	MaxPlayers          *int     `json:"max_players"          validate:"omitempty,min=3,max=25"`
	ImpostorsCount      *int     `json:"impostors_count"      validate:"omitempty,min=1,max=2"`
	DiscussionRounds    *int     `json:"discussion_rounds"    validate:"omitempty,min=1,max=5"`
	HintShowCategory    *bool    `json:"hint_show_category"`
	HintShowFirstLetter *bool    `json:"hint_show_first_letter"`
	HintShowLetterCount *bool    `json:"hint_show_letter_count"`
	HintShowWordHints   *bool    `json:"hint_show_word_hints"`
	Visibility          *string  `json:"visibility"           validate:"omitempty,oneof=public private"`
	PrivateMode         *string  `json:"private_mode"         validate:"omitempty,oneof=approval pin"`
	Pin                 *string  `json:"pin"                  validate:"omitempty,min=4,max=8"`
	IsBetting           *bool    `json:"is_betting"`
	BetAmount           *float64 `json:"bet_amount"           validate:"omitempty,min=0,max=1000"`
	BetCurrency         *string  `json:"bet_currency"         validate:"omitempty,len=3"`
	CategoryIDs         []string `json:"category_ids"         validate:"omitempty,dive,uuid4"`
}

type JoinRoomRequest struct {
	Code  string `json:"code"  validate:"omitempty"`
	Token string `json:"token" validate:"omitempty"`
	Pin   string `json:"pin"   validate:"omitempty"`
}

type JoinRoomResponse struct {
	Room    *RoomResponse `json:"room"`
	Pending bool          `json:"pending"`
}

type ApproveMemberRequest struct {
	UserID  string `json:"user_id" validate:"required,uuid4"`
	Approve bool   `json:"approve"`
}

// MemberActionRequest representa una acción del admin sobre un miembro de la sala.
//   action = "kick"      → expulsa al miembro (status = kicked)
//   action = "spectator" → convierte a espectador
//   action = "player"    → restaura como jugador (approved)
type MemberActionRequest struct {
	Action string `json:"action" validate:"required,oneof=kick spectator player"`
}

// ============ GAME ============

type VoteRequest struct {
	RoundID  string `json:"round_id"  validate:"required,uuid4"`
	TargetID string `json:"target_id" validate:"required,uuid4"`
}

type ClueRequest struct {
	Content string `json:"content" validate:"required,min=1,max=160"`
}

type EarlyVotingAnswerRequest struct {
	Accept bool `json:"accept"`
}

type TypingRequest struct {
	IsTyping bool `json:"is_typing"`
}

type MessageDTO struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	Name            string    `json:"name"`
	AvatarChar      string    `json:"avatar_char"`
	AvatarBg        string    `json:"avatar_bg"`
	AvatarColor     string    `json:"avatar_color"`
	DiscussionRound int       `json:"discussion_round"`
	Content         string    `json:"content"`
	CreatedAt       time.Time `json:"created_at"`
}

type StartRoundResponse struct {
	RoundID    string  `json:"round_id"`
	Category   string  `json:"category,omitempty"`
	WordHint   string  `json:"word_hint,omitempty"` // sólo para el impostor; el resto recibe la palabra
	Word       string  `json:"word,omitempty"`
	IsImpostor bool    `json:"is_impostor"`
}

type FinishRoundResponse struct {
	ImpostorsWon bool               `json:"impostors_won"`
	TotalPotUSD  float64            `json:"total_pot_usd"`
	HouseFeeUSD  float64            `json:"house_fee_usd"`
	Payouts      map[string]float64 `json:"payouts"`
}

// ============ HISTORIAL DE RONDAS ============

type RoundHistoryImpostor struct {
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	AvatarChar  string `json:"avatar_char"`
	AvatarBg    string `json:"avatar_bg"`
	AvatarColor string `json:"avatar_color"`
}

type RoundHistoryEntry struct {
	RoundID      string                 `json:"round_id"`
	RoundNumber  int                    `json:"round_number"`
	FinishedAt   time.Time              `json:"finished_at"`
	ImpostorsWon bool                   `json:"impostors_won"`
	Word         string                 `json:"word"`
	CategoryName string                 `json:"category_name"`
	Impostors    []RoundHistoryImpostor `json:"impostors"`
}

type RoomHistoryResponse struct {
	Rounds          []RoundHistoryEntry `json:"rounds"`
	TotalRounds     int                 `json:"total_rounds"`
	ImpostorWins    int                 `json:"impostor_wins"`
	CrewWins        int                 `json:"crew_wins"`
}

// ============ STATS DEL USUARIO POR JUEGO ============

// ImpostorStatsDTO — métricas all-time del jugador en el juego Impostor.
type ImpostorStatsDTO struct {
	RoundsPlayed  int        `json:"rounds_played"`
	TimesImpostor int        `json:"times_impostor"`
	ImpostorWins  int        `json:"impostor_wins"`
	CrewWins      int        `json:"crew_wins"`
	TotalWins     int        `json:"total_wins"`
	WinRate       float64    `json:"win_rate"`        // 0-1
	LiarRate      float64    `json:"liar_rate"`       // win-rate como impostor
	Level         string     `json:"level"`           // novato/aprendiz/intermedio/experto/leyenda
	FirstPlayedAt *time.Time `json:"first_played_at,omitempty"`
	LastPlayedAt  *time.Time `json:"last_played_at,omitempty"`
}

// UserStatsResponse — paquete de stats por juego para el endpoint /me/stats.
//
// El mapa `games` permite extensión sin cambiar el shape: cada juego nuevo
// agrega su clave (ej. "tutti-frutti"). Cada valor es la struct específica.
type UserStatsResponse struct {
	Games map[string]any `json:"games"`
}

// ============ WALLET ============

type WalletTxResponse struct {
	ID            string         `json:"id"`
	Type          string         `json:"type"`
	Amount        float64        `json:"amount"`
	Currency      string         `json:"currency"`
	BalanceAfter  float64        `json:"balance_after"`
	ReferenceKind string         `json:"reference_kind,omitempty"`
	ReferenceID   *string        `json:"reference_id,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

type DepositRequest struct {
	Amount   float64 `json:"amount"   validate:"required,gt=0"`
	Currency string  `json:"currency" validate:"required,len=3"`
}
