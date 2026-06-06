package device

import (
	"context"
	"net"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type Platform string

const (
	PlatformWeb     Platform = "web"
	PlatformIOS     Platform = "ios"
	PlatformAndroid Platform = "android"
	PlatformDesktop Platform = "desktop"
	PlatformOther   Platform = "other"
)

type Device struct {
	ID            shared.ID
	UserID        shared.ID
	Platform      Platform
	DeviceName    string
	UserAgent     string
	IPAddress     net.IP
	LocationLabel string
	Fingerprint   string
	FirstSeenAt   time.Time
	LastSeenAt    time.Time
	RevokedAt     *time.Time
}

type Repository interface {
	UpsertOnLogin(ctx context.Context, d *Device) (*Device, error)
	ListByUser(ctx context.Context, userID shared.ID) ([]*Device, error)
	Revoke(ctx context.Context, id, userID shared.ID) error
	TouchLastSeen(ctx context.Context, id shared.ID) error
}
