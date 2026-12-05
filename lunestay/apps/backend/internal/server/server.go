// Package server assembles the HTTP router. main and the tests both build
// their handler here, so what the tests exercise is what production serves.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Centrine-O/lunestay/apps/backend/internal/admin"
	"github.com/Centrine-O/lunestay/apps/backend/internal/auth"
	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
	"github.com/Centrine-O/lunestay/apps/backend/internal/mail"
	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
	"github.com/Centrine-O/lunestay/apps/backend/internal/users"
)

// Deps is everything the router needs.
type Deps struct {
	Config config.Config
	DB     *pgxpool.Pool
	Redis  *redis.Client
	Mailer mail.Mailer
	Log    *slog.Logger
	Now    func() time.Time
	// Google may be nil, which turns Google sign-in off.
	Google auth.GoogleProvider
	// Storage holds uploaded photos. It is built by the caller rather than
	// here so a test can point it at a temporary directory.
	Storage storage.Storage
}

// New builds the HTTP handler.
func New(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}

	queries := sqlc.New(d.DB)
	sessions := session.NewStore(d.Redis, d.Now)
	limiter := httpx.NewRateLimiter(d.Redis, d.Now)

	authService := auth.NewService(queries, d.DB, sessions, d.Mailer, d.Config, d.Now)
	authHandlers := auth.NewHandlers(authService, limiter, d.Config.TrustedProxies, d.Config.IsProd(), d.Google)
	userHandlers := users.NewHandlers(queries)
	adminHandlers := admin.NewHandlers(admin.NewService(queries, sessions))
	listingHandlers := listings.NewHandlers(listings.NewService(queries, d.DB, d.Storage, d.Now))

	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.Logger(d.Log))
	r.Use(httpx.Recover)
	r.Use(httpx.LoadSession(sessions, authService.LoadCurrentUser, d.Config.IsProd()))

	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(d))

	r.Route("/api/v1", func(r chi.Router) {
		// Every state-changing call must come from the app's own origin.
		r.Use(httpx.RequireSameOrigin(d.Config.AppBaseURL))

		r.Route("/auth", authHandlers.Routes)
		userHandlers.Routes(r, httpx.RequireUser, httpx.RequireVerified)
		adminHandlers.Routes(r, httpx.RequireAdmin)
		listingHandlers.Routes(r, httpx.RequireUser, httpx.RequireHost)
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "not_found", "No such endpoint."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusMethodNotAllowed, "method_not_allowed", "That method is not allowed here."))
	})

	return r
}

// handleHealthz answers as long as the process is running. It touches no
// dependency, so a liveness probe never restarts the service over a slow DB.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReadyz reports whether the service can actually serve traffic.
func handleReadyz(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if d.DB == nil || d.DB.Ping(ctx) != nil {
			unavailable(w, r, "database")
			return
		}
		if d.Redis == nil || d.Redis.Ping(ctx).Err() != nil {
			unavailable(w, r, "redis")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func unavailable(w http.ResponseWriter, r *http.Request, dependency string) {
	httpx.LoggerFrom(r.Context()).Warn("readiness check failed", slog.String("dependency", dependency))
	httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
}
