package user

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type Status string

const (
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
	StatusDeleted   Status = "deleted"
)

type User struct {
	ID                 shared.ID
	Name               string
	Email              string
	EmailVerifiedAt    *time.Time
	PasswordHash       string
	BirthDate          time.Time
	CountryCode        string  // ISO-3166-1 alpha-2
	CurrencyCode       string  // ISO-4217
	AvatarURL          string
	AvatarChar         string  // blob | round | ghost | bean | robot | cat
	AvatarBg           string  // #RRGGBB
	AvatarColor        string  // #RRGGBB
	LangCode           string  // ISO-639-1 (es, en, fr, ...)
	Balance            float64 // expresado en CurrencyCode
	Status             Status
	LastProfileUpdate  *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type Repository interface {
	Create(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id shared.ID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	UpdateProfile(ctx context.Context, u *User) error
	UpdatePasswordHash(ctx context.Context, id shared.ID, hash string) error
	UpdateBalance(ctx context.Context, id shared.ID, newBalance float64) error
	ExistsEmail(ctx context.Context, email string) (bool, error)
}
