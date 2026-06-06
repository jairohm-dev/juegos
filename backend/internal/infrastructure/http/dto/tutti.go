package dto

import "time"

// ===== Tutti Frutti DTOs =====

type TuttiMemberDTO struct {
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	AvatarChar  string `json:"avatar_char"`
	AvatarBg    string `json:"avatar_bg"`
	AvatarColor string `json:"avatar_color"`
	Status      string `json:"status"`
	Score       int    `json:"score"`
}

type TuttiRoomResponse struct {
	ID               string           `json:"id"`
	Code             string           `json:"code"`
	OwnerID          string           `json:"owner_id"`
	OwnerName        string           `json:"owner_name,omitempty"`
	OwnerAvatarChar  string           `json:"owner_avatar_char,omitempty"`
	OwnerAvatarBg    string           `json:"owner_avatar_bg,omitempty"`
	OwnerAvatarColor string           `json:"owner_avatar_color,omitempty"`
	Name             string           `json:"name"`
	Status           string           `json:"status"`
	MaxPlayers       int              `json:"max_players"`
	TotalRounds      int              `json:"total_rounds"`
	CurrentRound     int              `json:"current_round"`
	LetterMode       string           `json:"letter_mode"`
	CurrentLetter    string           `json:"current_letter,omitempty"`
	Categories       []string         `json:"categories"`
	Visibility       string           `json:"visibility"`
	PrivateMode      *string          `json:"private_mode,omitempty"`
	InviteLink       string           `json:"invite_link"`
	JoinURL          string           `json:"join_url"`
	Members          []TuttiMemberDTO `json:"members,omitempty"`
	MembersCount     int              `json:"members_count"`
	CreatedAt        time.Time        `json:"created_at"`
}

type CreateTuttiRoomRequest struct {
	Name        string   `json:"name"            validate:"required,min=2,max=80"`
	MaxPlayers  int      `json:"max_players"     validate:"required,min=3,max=25"`
	TotalRounds int      `json:"total_rounds"    validate:"required,min=1,max=10"`
	LetterMode  string   `json:"letter_mode"     validate:"omitempty,oneof=random manual"`
	Categories  []string `json:"categories"      validate:"required,min=1,dive,min=1,max=50"`
	Visibility  string   `json:"visibility"      validate:"omitempty,oneof=public private"`
	PrivateMode string   `json:"private_mode"    validate:"omitempty,oneof=pin approval"`
	Pin         string   `json:"pin"             validate:"omitempty,min=4,max=8"`
}

type UpdateTuttiRoomRequest struct {
	Name        *string  `json:"name"`
	MaxPlayers  *int     `json:"max_players"`
	TotalRounds *int     `json:"total_rounds"`
	LetterMode  *string  `json:"letter_mode"`
	Categories  []string `json:"categories"`
	Visibility  *string  `json:"visibility"`
	PrivateMode *string  `json:"private_mode"`
	Pin         *string  `json:"pin"`
}

type JoinTuttiRoomRequest struct {
	Code string `json:"code" validate:"required,len=6"`
	Pin  string `json:"pin"  validate:"omitempty,min=4,max=8"`
}

type ApproveTuttiMemberRequest struct {
	UserID  string `json:"user_id" validate:"required,uuid4"`
	Approve bool   `json:"approve"`
}

type StartTuttiRoundRequest struct {
	Letter string `json:"letter,omitempty"`
}

type TuttiAnswerDTO struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	Category string `json:"category"`
	Text     string `json:"text"`
	Points   int    `json:"points"`
}

type SubmitTuttiAnswerRequest struct {
	RoundID  string `json:"round_id"  validate:"required,uuid4"`
	Category string `json:"category"  validate:"required"`
	Text     string `json:"text"`
}

type StopTuttiRequest struct {
	RoundID string `json:"round_id" validate:"required,uuid4"`
}

type VoteTuttiRequest struct {
	AnswerID string `json:"answer_id" validate:"required,uuid4"`
	Approved bool   `json:"approved"`
}

type TuttiRoundResponse struct {
	ID          string  `json:"id"`
	RoundNumber int     `json:"round_number"`
	Letter      string  `json:"letter"`
	StoppedAt   *time.Time `json:"stopped_at,omitempty"`
	StoppedBy   string  `json:"stopped_by,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

type TuttiVoteDTO struct {
	AnswerID string `json:"answer_id"`
	VoterID  string `json:"voter_id"`
	Approved bool   `json:"approved"`
}

type FinishTuttiRoundResponse struct {
	GameOver bool             `json:"game_over"`
	Answers  []TuttiAnswerDTO `json:"answers"`
	Votes    []TuttiVoteDTO   `json:"votes"`
}
