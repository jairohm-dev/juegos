package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/user"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type UserRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) *UserRepo { return &UserRepo{db: db} }

func (r *UserRepo) Create(ctx context.Context, u *user.User) error {
	const q = `
		INSERT INTO users (id, name, email, password_hash, birth_date, country_code,
		                   currency_code, avatar_url, avatar_char, avatar_bg,
		                   avatar_color, lang_code, balance, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`
	_, err := r.db.Exec(ctx, q,
		u.ID, u.Name, u.Email, u.PasswordHash, u.BirthDate, u.CountryCode,
		u.CurrencyCode, nullStr(u.AvatarURL),
		defaultStr(u.AvatarChar, "blob"),
		defaultStr(u.AvatarBg, "#7c5cff"),
		defaultStr(u.AvatarColor, "#ffffff"),
		defaultStr(u.LangCode, "es"),
		u.Balance, string(u.Status),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("email already registered")
		}
		return apperr.Wrap(apperr.CodeInternal, "create user", err)
	}
	return nil
}

const userSelectCols = `
	id,name,email,email_verified_at,password_hash,birth_date,country_code,
	currency_code,COALESCE(avatar_url,''),avatar_char,avatar_bg,avatar_color,lang_code,
	balance,status,last_profile_update,created_at,updated_at
`

func (r *UserRepo) GetByID(ctx context.Context, id shared.ID) (*user.User, error) {
	return r.queryOne(ctx, `SELECT `+userSelectCols+` FROM users WHERE id = $1`, id)
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*user.User, error) {
	return r.queryOne(ctx, `SELECT `+userSelectCols+` FROM users WHERE email = $1`, email)
}

func (r *UserRepo) queryOne(ctx context.Context, q string, arg any) (*user.User, error) {
	u := &user.User{}
	var status string
	var verified, lastUpd *time.Time
	err := r.db.QueryRow(ctx, q, arg).Scan(
		&u.ID, &u.Name, &u.Email, &verified, &u.PasswordHash, &u.BirthDate,
		&u.CountryCode, &u.CurrencyCode, &u.AvatarURL,
		&u.AvatarChar, &u.AvatarBg, &u.AvatarColor, &u.LangCode,
		&u.Balance, &status, &lastUpd, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("user not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load user", err)
	}
	u.Status = user.Status(status)
	u.EmailVerifiedAt = verified
	u.LastProfileUpdate = lastUpd
	return u, nil
}

func (r *UserRepo) UpdateProfile(ctx context.Context, u *user.User) error {
	const q = `
		UPDATE users SET
		    name = $2,
		    country_code = $3,
		    currency_code = $4,
		    avatar_url = $5,
		    avatar_char = $6,
		    avatar_bg = $7,
		    avatar_color = $8,
		    lang_code = $9,
		    last_profile_update = NOW()
		WHERE id = $1
	`
	_, err := r.db.Exec(ctx, q, u.ID, u.Name, u.CountryCode, u.CurrencyCode,
		nullStr(u.AvatarURL),
		defaultStr(u.AvatarChar, "blob"),
		defaultStr(u.AvatarBg, "#7c5cff"),
		defaultStr(u.AvatarColor, "#ffffff"),
		defaultStr(u.LangCode, "es"))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update profile", err)
	}
	return nil
}

func (r *UserRepo) UpdatePasswordHash(ctx context.Context, id shared.ID, hash string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, hash)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update password", err)
	}
	return nil
}

func (r *UserRepo) UpdateBalance(ctx context.Context, id shared.ID, newBalance float64) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET balance = $2 WHERE id = $1`, id, newBalance)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update balance", err)
	}
	return nil
}

func (r *UserRepo) ExistsEmail(ctx context.Context, email string) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT 1 FROM users WHERE email = $1`, email).Scan(&n)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, apperr.Wrap(apperr.CodeInternal, "check email", err)
	}
	return true, nil
}
