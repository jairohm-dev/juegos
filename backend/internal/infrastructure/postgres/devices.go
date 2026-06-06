package postgres

import (
	"context"
	"errors"
	"net"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/device"
	"juegoimpostor.local/backend/internal/domain/shared"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type DeviceRepo struct{ db *pgxpool.Pool }

func NewDeviceRepo(db *pgxpool.Pool) *DeviceRepo { return &DeviceRepo{db: db} }

func (r *DeviceRepo) UpsertOnLogin(ctx context.Context, d *device.Device) (*device.Device, error) {
	const q = `
		INSERT INTO devices (user_id, platform, device_name, user_agent, ip_address,
		                     location_label, fingerprint)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (user_id, fingerprint) DO UPDATE
		   SET last_seen_at = NOW(),
		       ip_address   = EXCLUDED.ip_address,
		       user_agent   = EXCLUDED.user_agent,
		       device_name  = EXCLUDED.device_name,
		       location_label = EXCLUDED.location_label,
		       revoked_at   = NULL
		RETURNING id, first_seen_at, last_seen_at
	`
	err := r.db.QueryRow(ctx, q,
		d.UserID, string(d.Platform), nullStr(d.DeviceName), nullStr(d.UserAgent),
		ipOrNil(d.IPAddress), nullStr(d.LocationLabel), d.Fingerprint,
	).Scan(&d.ID, &d.FirstSeenAt, &d.LastSeenAt)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "upsert device", err)
	}
	return d, nil
}

func (r *DeviceRepo) ListByUser(ctx context.Context, userID shared.ID) ([]*device.Device, error) {
	const q = `
		SELECT id, user_id, platform, COALESCE(device_name,''), COALESCE(user_agent,''),
		       ip_address, COALESCE(location_label,''), fingerprint,
		       first_seen_at, last_seen_at, revoked_at
		FROM devices
		WHERE user_id = $1
		ORDER BY last_seen_at DESC
	`
	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list devices", err)
	}
	defer rows.Close()

	out := []*device.Device{}
	for rows.Next() {
		d := &device.Device{}
		var platform string
		var ip *net.IP
		if err := rows.Scan(&d.ID, &d.UserID, &platform, &d.DeviceName, &d.UserAgent,
			&ip, &d.LocationLabel, &d.Fingerprint,
			&d.FirstSeenAt, &d.LastSeenAt, &d.RevokedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan device", err)
		}
		d.Platform = device.Platform(platform)
		if ip != nil {
			d.IPAddress = *ip
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *DeviceRepo) Revoke(ctx context.Context, id, userID shared.ID) error {
	const q = `UPDATE devices SET revoked_at = NOW() WHERE id = $1 AND user_id = $2`
	tag, err := r.db.Exec(ctx, q, id, userID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "revoke device", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("device not found")
	}
	return nil
}

func (r *DeviceRepo) TouchLastSeen(ctx context.Context, id shared.ID) error {
	_, err := r.db.Exec(ctx, `UPDATE devices SET last_seen_at = NOW() WHERE id = $1`, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return apperr.Wrap(apperr.CodeInternal, "touch device", err)
	}
	return nil
}

func ipOrNil(ip net.IP) any {
	if ip == nil {
		return nil
	}
	return ip.String()
}
