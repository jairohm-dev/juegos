package middleware

import (
	"net"
	"net/http"
	"strings"

	"juegoimpostor.local/backend/internal/infrastructure/security"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

// SecurityHeaders aplica cabeceras de hardening estándar.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		// CSP compatible con la SPA servida por el mismo Go binary:
		//   - script-src 'self'  → bundles de Vite en /assets/
		//   - style-src 'self' 'unsafe-inline' → <style> en componentes + Google Fonts
		//   - font-src https://fonts.gstatic.com → tipografías Google
		//   - img-src data: + https: → avatares SVG inline + categorías remotas
		//   - connect-src 'self' ws: wss: → fetch + WebSocket al mismo origen
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self'; "+
				"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; "+
				"font-src 'self' https://fonts.gstatic.com data:; "+
				"img-src 'self' data: https:; "+
				"connect-src 'self' ws: wss:; "+
				"frame-ancestors 'none'; "+
				"base-uri 'self'; "+
				"form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// RateLimit por IP.
//
// Skips:
//   - WebSocket upgrades (/api/v1/ws/*): la conexión vive minutos, el rate
//     limiting no aporta nada útil y los retries rápidos del cliente agotan
//     el bucket en milisegundos (causando "WS failed" por 429 → upgrade falla).
//     La auth del WS está en el query param ?access_token y eso es suficiente.
//   - Health checks (/health): no autenticados, pueden ser hammered por probes.
//   - Assets estáticos (/assets/*, *.js, *.css, *.svg, etc): el SPA carga
//     muchos archivos al inicio; rate-limitar el bundle de Vite rompe la SPA.
func RateLimit(l *security.IPLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if shouldSkipRateLimit(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if !l.Allow(clientIP(r)) {
				WriteError(w, apperr.New(apperr.CodeRateLimited, "rate limit exceeded"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func shouldSkipRateLimit(path string) bool {
	if strings.HasPrefix(path, "/api/v1/ws/") {
		return true
	}
	if path == "/health" {
		return true
	}
	if strings.HasPrefix(path, "/assets/") {
		return true
	}
	switch {
	case strings.HasSuffix(path, ".js"),
		strings.HasSuffix(path, ".css"),
		strings.HasSuffix(path, ".svg"),
		strings.HasSuffix(path, ".png"),
		strings.HasSuffix(path, ".jpg"),
		strings.HasSuffix(path, ".jpeg"),
		strings.HasSuffix(path, ".webp"),
		strings.HasSuffix(path, ".woff"),
		strings.HasSuffix(path, ".woff2"),
		strings.HasSuffix(path, ".ico"),
		strings.HasSuffix(path, ".map"):
		return true
	}
	return false
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if rip := r.Header.Get("X-Real-IP"); rip != "" {
		return rip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func ClientIP(r *http.Request) net.IP {
	return net.ParseIP(clientIP(r))
}
