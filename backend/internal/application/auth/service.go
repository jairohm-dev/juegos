package auth

import (
	"context"
	"net"
	"strings"
	"time"

	"juegoimpostor.local/backend/internal/domain/device"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/user"
	"juegoimpostor.local/backend/internal/infrastructure/postgres"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/random"
)

type RegisterInput struct {
	Name         string
	Email        string
	Password     string
	BirthDate    time.Time
	CountryCode  string
	CurrencyCode string
	AvatarURL    string
	AvatarChar   string
	AvatarBg     string
	AvatarColor  string
	LangCode     string
}

type LoginInput struct {
	Email    string
	Password string

	IP         net.IP
	UserAgent  string
	Platform   device.Platform
	DeviceName string
	Fingerprint string
}

type TokenPair struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

type Service struct {
	users         user.Repository
	devices       device.Repository
	refreshTokens *postgres.RefreshTokenRepo
	hasher        security.Hasher
	jwt           *security.JWTManager
	refreshTTL    time.Duration
}

func NewService(
	users user.Repository,
	devices device.Repository,
	refreshTokens *postgres.RefreshTokenRepo,
	hasher security.Hasher,
	jwt *security.JWTManager,
	refreshTTL time.Duration,
) *Service {
	return &Service{
		users:         users,
		devices:       devices,
		refreshTokens: refreshTokens,
		hasher:        hasher,
		jwt:           jwt,
		refreshTTL:    refreshTTL,
	}
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (*user.User, error) {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	in.CountryCode = strings.ToUpper(in.CountryCode)
	in.CurrencyCode = strings.ToUpper(in.CurrencyCode)

	if len(in.Password) < 8 {
		return nil, apperr.Invalid("password must be at least 8 characters")
	}
	if age := yearsBetween(in.BirthDate, time.Now()); age < 18 {
		return nil, apperr.Invalid("you must be at least 18 years old")
	}
	if len(in.CountryCode) != 2 {
		return nil, apperr.Invalid("country_code must be ISO-3166-1 alpha-2")
	}
	if len(in.CurrencyCode) != 3 {
		return nil, apperr.Invalid("currency_code must be ISO-4217")
	}

	hashed, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "hash password", err)
	}
	u := &user.User{
		ID:           shared.NewID(),
		Name:         in.Name,
		Email:        in.Email,
		PasswordHash: hashed,
		BirthDate:    in.BirthDate,
		CountryCode:  in.CountryCode,
		CurrencyCode: in.CurrencyCode,
		AvatarURL:    in.AvatarURL,
		AvatarChar:   in.AvatarChar,
		AvatarBg:     in.AvatarBg,
		AvatarColor:  in.AvatarColor,
		LangCode:     in.LangCode,
		Status:       user.StatusActive,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*user.User, *device.Device, *TokenPair, error) {
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	u, err := s.users.GetByEmail(ctx, in.Email)
	if err != nil {
		if ae, ok := apperr.As(err); ok && ae.Code == apperr.CodeNotFound {
			return nil, nil, nil, apperr.Unauthorized("invalid credentials")
		}
		return nil, nil, nil, err
	}
	if u.Status != user.StatusActive {
		return nil, nil, nil, apperr.Forbidden("user not active")
	}
	ok, err := s.hasher.Compare(in.Password, u.PasswordHash)
	if err != nil || !ok {
		return nil, nil, nil, apperr.Unauthorized("invalid credentials")
	}

	d := &device.Device{
		UserID:      u.ID,
		Platform:    in.Platform,
		DeviceName:  in.DeviceName,
		UserAgent:   in.UserAgent,
		IPAddress:   in.IP,
		Fingerprint: ensureFingerprint(in.Fingerprint),
	}
	d, err = s.devices.UpsertOnLogin(ctx, d)
	if err != nil {
		return nil, nil, nil, err
	}

	pair, err := s.issueTokens(ctx, u.ID, d.ID, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	return u, d, pair, nil
}

func (s *Service) Refresh(ctx context.Context, rawRefresh string) (*TokenPair, error) {
	claims, err := s.jwt.Parse(security.TokenRefresh, rawRefresh)
	if err != nil {
		return nil, apperr.Unauthorized("invalid refresh token")
	}
	hash := security.HashToken(rawRefresh)
	stored, err := s.refreshTokens.GetByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if stored.RevokedAt != nil {
		// reuso detectado: revocamos toda la familia
		_ = s.refreshTokens.RevokeFamily(ctx, stored.ID)
		return nil, apperr.Unauthorized("refresh token reuse detected")
	}
	if time.Now().After(stored.ExpiresAt) {
		return nil, apperr.Unauthorized("refresh token expired")
	}
	userID, err := shared.ParseID(claims.UserID)
	if err != nil {
		return nil, apperr.Unauthorized("invalid token subject")
	}

	if err := s.refreshTokens.Revoke(ctx, stored.ID); err != nil {
		return nil, err
	}

	deviceID := stored.DeviceID
	pair, err := s.issueTokens(ctx, userID, optID(deviceID), &stored.ID)
	if err != nil {
		return nil, err
	}
	return pair, nil
}

func (s *Service) Logout(ctx context.Context, rawRefresh string) error {
	hash := security.HashToken(rawRefresh)
	stored, err := s.refreshTokens.GetByHash(ctx, hash)
	if err != nil {
		return nil
	}
	return s.refreshTokens.Revoke(ctx, stored.ID)
}

func (s *Service) issueTokens(ctx context.Context, userID shared.ID, deviceID shared.ID, parent *shared.ID) (*TokenPair, error) {
	access, accessExp, err := s.jwt.Issue(security.TokenAccess, userID, deviceID.String())
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "issue access", err)
	}
	refresh, refreshExp, err := s.jwt.Issue(security.TokenRefresh, userID, deviceID.String())
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "issue refresh", err)
	}
	rec := &postgres.RefreshTokenRecord{
		ID:        shared.NewID(),
		UserID:    userID,
		DeviceID:  &deviceID,
		TokenHash: security.HashToken(refresh),
		ParentID:  parent,
		ExpiresAt: refreshExp,
	}
	if err := s.refreshTokens.Save(ctx, rec); err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:      access,
		RefreshToken:     refresh,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
	}, nil
}

func yearsBetween(from, to time.Time) int {
	years := to.Year() - from.Year()
	if to.YearDay() < from.YearDay() {
		years--
	}
	return years
}

func ensureFingerprint(fp string) string {
	fp = strings.TrimSpace(fp)
	if fp != "" {
		return fp
	}
	v, _ := random.HexToken(16)
	return v
}

func optID(p *shared.ID) shared.ID {
	if p == nil {
		return shared.ID{}
	}
	return *p
}
