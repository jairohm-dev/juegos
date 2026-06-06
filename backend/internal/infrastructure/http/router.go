package http

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"juegoimpostor.local/backend/internal/config"
	"juegoimpostor.local/backend/internal/infrastructure/http/handlers"
	"juegoimpostor.local/backend/internal/infrastructure/http/middleware"
	"juegoimpostor.local/backend/internal/infrastructure/security"
)

type RouterDeps struct {
	Config    *config.Config
	JWT       *security.JWTManager
	Limiter   *security.IPLimiter
	Auth      *handlers.AuthHandler
	User      *handlers.UserHandler
	Category  *handlers.CategoryHandler
	Room      *handlers.RoomHandler
	Game      *handlers.GameHandler
	Wallet    *handlers.WalletHandler
	Tutti     *handlers.TuttiHandler
	Games     *handlers.GamesHandler
	WS        *handlers.WSHandler
}

func New(d RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RealIP)
	r.Use(chimw.RequestID)
	r.Use(chimw.Recoverer)
	// IMPORTANTE: chimw.Timeout NO va en el chain global. Si se aplica a una
	// conexión WebSocket (que ya hizo Hijack del ResponseWriter), después de N
	// segundos intenta escribir un 503 y dispara:
	//   "http: response.WriteHeader on hijacked connection"
	// Se aplica abajo sólo a las rutas REST.
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.RateLimit(d.Limiter))

	// CORS: acepta los orígenes configurados explícitamente, además de
	// same-host (cuando el frontend y el backend salen del mismo dominio,
	// como en modo full / ngrok / Cloudflare Tunnel / custom domain).
	allowedOriginsSet := map[string]struct{}{}
	allowAny := false
	for _, o := range d.Config.CORS.AllowedOrigins {
		if o == "*" {
			allowAny = true
		}
		allowedOriginsSet[strings.ToLower(o)] = struct{}{}
	}
	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc: func(req *http.Request, origin string) bool {
			if origin == "" {
				return true
			}
			if allowAny {
				return true
			}
			if _, ok := allowedOriginsSet[strings.ToLower(origin)]; ok {
				return true
			}
			// Same-host: Origin.host == Request.Host. Permite que ngrok /
			// custom domain funcionen sin tocar CORS_ALLOWED_ORIGINS.
			if u, err := url.Parse(origin); err == nil {
				return strings.EqualFold(u.Host, req.Host)
			}
			return false
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Requested-With"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		middleware.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(api chi.Router) {
		// Rutas REST con timeout de 30s.
		api.Group(func(rest chi.Router) {
			rest.Use(chimw.Timeout(30 * time.Second))
			mountREST(rest, d)
		})

		// WebSocket — sin Timeout. El Hub maneja ping/pong y deadlines internos.
		api.Get("/ws/rooms/{id}", d.WS.Subscribe)
		// Canal lobby: eventos de creación/cambio/cierre de salas públicas
		// para que la HomePage los muestre en vivo.
		api.Get("/ws/lobby", d.WS.SubscribeLobby)
	})

	// SPA fallback: cualquier ruta no-API se atiende sirviendo el frontend
	// estático (con index.html como fallback para deep-links del router).
	// Si FRONTEND_DIST_DIR no está configurado (modo dev local), responde 503
	// y el usuario debe correr Vite por separado.
	if d.Config.App.FrontendDistDir != "" {
		r.Handle("/*", SPAHandler(d.Config.App.FrontendDistDir))
	}

	return r
}

func mountREST(api chi.Router, d RouterDeps) {
	api.Route("/auth", func(a chi.Router) {
		a.Post("/register", d.Auth.Register)
		a.Post("/login", d.Auth.Login)
		a.Post("/refresh", d.Auth.Refresh)
		a.Post("/logout", d.Auth.Logout)
	})

	api.Group(func(prot chi.Router) {
		prot.Use(middleware.Auth(d.JWT))
		prot.Get("/me", d.User.Me)
		prot.Patch("/me", d.User.Update)
		prot.Get("/me/devices", d.User.ListDevices)
		prot.Delete("/me/devices/{id}", d.User.RevokeDevice)
		prot.Get("/me/stats", d.User.Stats)

		prot.Get("/wallet/transactions", d.Wallet.History)
		prot.Post("/wallet/deposit", d.Wallet.Deposit)

		prot.Post("/rooms", d.Room.Create)
		prot.Get("/rooms/{id}", d.Room.Get)
		prot.Patch("/rooms/{id}", d.Room.Update)

		prot.Post("/rooms/{id}/approve", d.Room.Approve)
		prot.Post("/rooms/{id}/leave", d.Room.Leave)
		prot.Post("/rooms/{id}/members/{user_id}/action", d.Room.MemberAction)
		prot.Post("/rooms/{id}/start", d.Game.StartRound)
		prot.Post("/rooms/{id}/rounds/{round_id}/voting", d.Game.StartVoting)
		prot.Post("/rooms/{id}/rounds/{round_id}/request-voting", d.Game.RequestEarlyVoting)
		prot.Post("/rooms/{id}/rounds/{round_id}/request-voting/answer", d.Game.AnswerEarlyVoting)
		prot.Post("/rooms/{id}/rounds/{round_id}/extension", d.Game.ExtensionVote)
		prot.Post("/rooms/{id}/rounds/{round_id}/clue", d.Game.Clue)
		prot.Post("/rooms/{id}/typing", d.Game.Typing)
		prot.Get("/rooms/{id}/rounds/{round_id}/messages", d.Game.ListMessages)
		prot.Get("/rooms/{id}/history", d.Game.History)
		prot.Post("/rooms/{id}/vote", d.Game.Vote)
		prot.Delete("/rooms/{id}/vote", d.Game.Unvote)
		prot.Post("/rooms/{id}/rounds/{round_id}/finish", d.Game.FinishRound)
	})

	api.Get("/categories", d.Category.List)
	api.Get("/rooms", d.Room.ListPublic)

	// Dispatcher genérico: el frontend manda el code y nosotros buscamos en
	// todos los juegos. Devuelve {game, room_id} para que el cliente navegue.
	api.Group(func(g chi.Router) {
		g.Use(middleware.Auth(d.JWT))
		g.Post("/games/join", d.Games.JoinByCode)
	})

	// ===== Tutti Frutti =====
	//
	// Convención: cada juego nuevo cuelga de /games/<id>/... — esto facilita
	// que cuando se agreguen otros (pictionary, ahorcado...) tengan su propio
	// namespace sin colisionar con el del Impostor (que vive en /rooms para
	// compatibilidad histórica).
	api.Get("/games/tutti/rooms", d.Tutti.ListPublic)
	api.Group(func(prot chi.Router) {
		prot.Use(middleware.Auth(d.JWT))
		prot.Post  ("/games/tutti/rooms",                                   d.Tutti.Create)
		prot.Get   ("/games/tutti/rooms/{id}",                              d.Tutti.Get)
		prot.Patch ("/games/tutti/rooms/{id}",                              d.Tutti.Update)
		prot.Post  ("/games/tutti/rooms/join",                              d.Tutti.Join)
		prot.Post  ("/games/tutti/rooms/{id}/approve",                      d.Tutti.Approve)
		prot.Post  ("/games/tutti/rooms/{id}/start",                        d.Tutti.StartRound)
		prot.Post  ("/games/tutti/rooms/{id}/answer",                       d.Tutti.SubmitAnswer)
		prot.Post  ("/games/tutti/rooms/{id}/stop",                         d.Tutti.CallStop)
		prot.Post  ("/games/tutti/rooms/{id}/vote",                         d.Tutti.Vote)
		prot.Post  ("/games/tutti/rooms/{id}/rounds/{round_id}/finish",     d.Tutti.FinishRound)
		prot.Post  ("/games/tutti/rooms/{id}/reset",                        d.Tutti.Reset)
		prot.Post  ("/games/tutti/rooms/{id}/leave",                        d.Tutti.Leave)
	})

	// /rooms/join — si no hay sesión, devuelve 401 con redirect al login.
	api.Group(func(g chi.Router) {
		g.Use(middleware.Optional(d.JWT))
		g.Post("/rooms/join", d.Room.Join)
	})
}
