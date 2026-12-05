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

	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// Deps is everything the router needs. Later tasks add fields as the
// packages that provide them land.
type Deps struct {
	Config config.Config
	DB     *pgxpool.Pool
	Redis  *redis.Client
	Log    *slog.Logger
	Now    func() time.Time
}

// New builds the HTTP handler.
func New(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}

	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.Logger(d.Log))
	r.Use(httpx.Recover)

	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(d))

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
