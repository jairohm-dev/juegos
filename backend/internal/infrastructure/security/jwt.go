package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type TokenKind string

const (
	TokenAccess  TokenKind = "access"
	TokenRefresh TokenKind = "refresh"
)

type Claims struct {
	UserID   string    `json:"sub"`
	Kind     TokenKind `json:"kind"`
	DeviceID string    `json:"did,omitempty"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	accessSecret  []byte
	refreshSecret []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	issuer        string
}

func NewJWTManager(access, refresh []byte, accessTTL, refreshTTL time.Duration, issuer string) *JWTManager {
	return &JWTManager{
		accessSecret:  access,
		refreshSecret: refresh,
		accessTTL:     accessTTL,
		refreshTTL:    refreshTTL,
		issuer:        issuer,
	}
}

func (m *JWTManager) Issue(kind TokenKind, userID shared.ID, deviceID string) (string, time.Time, error) {
	var ttl time.Duration
	var secret []byte
	switch kind {
	case TokenAccess:
		ttl, secret = m.accessTTL, m.accessSecret
	case TokenRefresh:
		ttl, secret = m.refreshTTL, m.refreshSecret
	default:
		return "", time.Time{}, errors.New("unknown token kind")
	}
	now := time.Now()
	exp := now.Add(ttl)
	claims := Claims{
		UserID:   userID.String(),
		Kind:     kind,
		DeviceID: deviceID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(secret)
	return signed, exp, err
}

func (m *JWTManager) Parse(kind TokenKind, raw string) (*Claims, error) {
	var secret []byte
	switch kind {
	case TokenAccess:
		secret = m.accessSecret
	case TokenRefresh:
		secret = m.refreshSecret
	default:
		return nil, errors.New("unknown token kind")
	}
	tok, err := jwt.ParseWithClaims(raw, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	}, jwt.WithIssuer(m.issuer), jwt.WithLeeway(30*time.Second))
	if err != nil {
		return nil, err
	}
	c, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	if c.Kind != kind {
		return nil, errors.New("wrong token kind")
	}
	return c, nil
}

// HashToken devuelve sha256(token) en hex — lo que persistimos en la BD para refresh tokens.
func HashToken(token string) string {
	mac := hmac.New(sha256.New, []byte("refresh-token-hmac-key"))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}
