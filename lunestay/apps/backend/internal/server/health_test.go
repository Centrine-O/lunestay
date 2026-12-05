package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/server"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

func testDeps(t *testing.T) server.Deps {
	t.Helper()
	return server.Deps{
		Config: config.Config{
			Env:        "test",
			HTTPAddr:   ":8080",
			AppBaseURL: "http://localhost:3000",
		},
		DB:    testutil.DB(t),
		Redis: testutil.Redis(t),
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:   time.Now,
	}
}

func TestHealthz(t *testing.T) {
	h := server.New(testDeps(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Errorf("body = %s, want {\"status\":\"ok\"}", got)
	}
}

func TestReadyz(t *testing.T) {
	h := server.New(testDeps(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Errorf("body = %s, want {\"status\":\"ok\"}", got)
	}
}

func TestReadyzUnavailableWhenRedisIsDown(t *testing.T) {
	deps := testDeps(t)
	// A port nothing listens on: the Redis ping must fail.
	deps.Redis = redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
	})
	t.Cleanup(func() { _ = deps.Redis.Close() })

	h := server.New(deps)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"unavailable"}` {
		t.Errorf("body = %s, want {\"status\":\"unavailable\"}", got)
	}
}

func TestRequestIDIsEchoed(t *testing.T) {
	h := server.New(testDeps(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("X-Request-ID should be generated when the request has none")
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Errorf("X-Request-ID = %q, want the incoming \"abc-123\"", got)
	}
}
