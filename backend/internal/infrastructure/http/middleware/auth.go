package middleware

import (
	"context"
	"net/http"
	"strings"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type ctxKey int

const (
	ctxUserID ctxKey = iota
	ctxDeviceID
)

// Auth exige un access token válido.
func Auth(jwtMgr *security.JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := extractToken(r)
			if tok == "" {
				WriteError(w, apperr.Unauthorized("missing token"))
				return
			}
			claims, err := jwtMgr.Parse(security.TokenAccess, tok)
			if err != nil {
				WriteError(w, apperr.Unauthorized("invalid token"))
				return
			}
			userID, err := shared.ParseID(claims.UserID)
			if err != nil {
				WriteError(w, apperr.Unauthorized("invalid subject"))
				return
			}
			ctx := context.WithValue(r.Context(), ctxUserID, userID)
			if claims.DeviceID != "" {
				if did, err := shared.ParseID(claims.DeviceID); err == nil {
					ctx = context.WithValue(ctx, ctxDeviceID, did)
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Optional valida el token si está presente, pero no exige autenticación.
// Útil para endpoints como /rooms/join que aceptan invitados redirigiéndolos al login.
func Optional(jwtMgr *security.JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := extractToken(r)
			if tok != "" {
				if claims, err := jwtMgr.Parse(security.TokenAccess, tok); err == nil {
					if userID, err := shared.ParseID(claims.UserID); err == nil {
						ctx := context.WithValue(r.Context(), ctxUserID, userID)
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func UserIDFromContext(ctx context.Context) (shared.ID, bool) {
	v, ok := ctx.Value(ctxUserID).(shared.ID)
	return v, ok
}

func DeviceIDFromContext(ctx context.Context) (shared.ID, bool) {
	v, ok := ctx.Value(ctxDeviceID).(shared.ID)
	return v, ok
}

func extractToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h != "" {
		const p = "Bearer "
		if strings.HasPrefix(h, p) {
			return strings.TrimSpace(h[len(p):])
		}
	}
	if c, err := r.Cookie("access_token"); err == nil {
		return c.Value
	}
	return ""
}
