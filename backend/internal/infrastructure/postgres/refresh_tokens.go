package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/shared"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type RefreshTokenRecord struct {
	ID        shared.ID
	UserID    shared.ID
	DeviceID  *shared.ID
	ParentID  *shared.ID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type RefreshTokenRepo struct{ db *pgxpool.Pool }

func NewRefreshTokenRepo(db *pgxpool.Pool) *RefreshTokenRepo { return &RefreshTokenRepo{db: db} }

func (r *RefreshTokenRepo) Save(ctx context.Context, rt *RefreshTokenRecord) error {
	const q = `
		INSERT INTO refresh_tokens (id, user_id, device_id, token_hash, parent_id, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`
	_, err := r.db.Exec(ctx, q, rt.ID, rt.UserID, rt.DeviceID, rt.TokenHash, rt.ParentID, rt.ExpiresAt)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "save refresh token", err)
	}
	return nil
}

func (r *RefreshTokenRepo) GetByHash(ctx context.Context, hash string) (*RefreshTokenRecord, error) {
	const q = `
		SELECT id, user_id, device_id, token_hash, parent_id, expires_at, revoked_at, created_at
		FROM refresh_tokens WHERE token_hash = $1
	`
	rt := &RefreshTokenRecord{}
	err := r.db.QueryRow(ctx, q, hash).Scan(
		&rt.ID, &rt.UserID, &rt.DeviceID, &rt.TokenHash, &rt.ParentID,
		&rt.ExpiresAt, &rt.RevokedAt, &rt.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Unauthorized("refresh token not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load refresh token", err)
	}
	return rt, nil
}

func (r *RefreshTokenRepo) Revoke(ctx context.Context, id shared.ID) error {
	_, err := r.db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "revoke refresh token", err)
	}
	return nil
}

// RevokeFamily marca como revocado todo el árbol que comparta el mismo ancestro.
// Se usa cuando se detecta reuso de un refresh token.
func (r *RefreshTokenRepo) RevokeFamily(ctx context.Context, anyTokenID shared.ID) error {
	const q = `
		WITH RECURSIVE family AS (
		    SELECT id, parent_id FROM refresh_tokens WHERE id = $1
		    UNION
		    SELECT rt.id, rt.parent_id
		    FROM refresh_tokens rt JOIN family f ON rt.parent_id = f.id OR rt.id = f.parent_id
		)
		UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE id IN (SELECT id FROM family) AND revoked_at IS NULL
	`
	_, err := r.db.Exec(ctx, q, anyTokenID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "revoke token family", err)
	}
	return nil
}
