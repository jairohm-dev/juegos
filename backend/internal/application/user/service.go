package user

import (
	"context"
	"strings"

	"juegoimpostor.local/backend/internal/domain/device"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/user"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type Service struct {
	users   user.Repository
	devices device.Repository
}

func New(users user.Repository, devices device.Repository) *Service {
	return &Service{users: users, devices: devices}
}

type UpdateProfileInput struct {
	Name         *string
	CountryCode  *string
	CurrencyCode *string
	AvatarURL    *string
	AvatarChar   *string
	AvatarBg     *string
	AvatarColor  *string
	LangCode     *string
}

func (s *Service) GetMe(ctx context.Context, id shared.ID) (*user.User, error) {
	return s.users.GetByID(ctx, id)
}

func (s *Service) UpdateProfile(ctx context.Context, id shared.ID, in UpdateProfileInput) (*user.User, error) {
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if len(n) < 2 {
			return nil, apperr.Invalid("name too short")
		}
		u.Name = n
	}
	if in.CountryCode != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.CountryCode))
		if len(c) != 2 {
			return nil, apperr.Invalid("country_code must be ISO-3166-1 alpha-2")
		}
		u.CountryCode = c
	}
	if in.CurrencyCode != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.CurrencyCode))
		if len(c) != 3 {
			return nil, apperr.Invalid("currency_code must be ISO-4217")
		}
		u.CurrencyCode = c
	}
	if in.AvatarURL != nil {
		u.AvatarURL = strings.TrimSpace(*in.AvatarURL)
	}
	if in.AvatarChar != nil  { u.AvatarChar  = *in.AvatarChar  }
	if in.AvatarBg != nil    { u.AvatarBg    = *in.AvatarBg    }
	if in.AvatarColor != nil { u.AvatarColor = *in.AvatarColor }
	if in.LangCode != nil    { u.LangCode    = strings.ToLower(*in.LangCode) }
	if err := s.users.UpdateProfile(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) ListDevices(ctx context.Context, id shared.ID) ([]*device.Device, error) {
	return s.devices.ListByUser(ctx, id)
}

func (s *Service) RevokeDevice(ctx context.Context, userID, deviceID shared.ID) error {
	return s.devices.Revoke(ctx, deviceID, userID)
}
