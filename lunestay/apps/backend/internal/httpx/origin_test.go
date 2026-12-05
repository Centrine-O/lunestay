package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

const appBaseURL = "http://localhost:3000"

// guarded wraps a handler that records whether it was reached.
func guarded(t *testing.T) (http.Handler, *bool) {
	t.Helper()
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})
	return httpx.RequireSameOrigin(appBaseURL)(next), &reached
}

func TestRequireSameOriginAllowsMatchingOrigin(t *testing.T) {
	h, reached := guarded(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", appBaseURL)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if !*reached || rec.Code != http.StatusOK {
		t.Fatalf("same-origin POST should pass; reached=%v status=%d", *reached, rec.Code)
	}
}

func TestRequireSameOriginRejectsForeignOrigin(t *testing.T) {
	h, reached := guarded(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if *reached {
		t.Error("handler must not run for a cross-site POST")
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "bad_origin") {
		t.Errorf("body should carry code bad_origin; got %s", rec.Body.String())
	}
}

func TestRequireSameOriginRejectsMissingOriginAndReferer(t *testing.T) {
	h, reached := guarded(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if *reached {
		t.Error("handler must not run for a POST with neither Origin nor Referer")
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "bad_origin") {
		t.Errorf("body should carry code bad_origin; got %s", rec.Body.String())
	}
}

func TestRequireSameOriginFallsBackToReferer(t *testing.T) {
	h, reached := guarded(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Referer", appBaseURL+"/login")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if !*reached || rec.Code != http.StatusOK {
		t.Fatalf("a POST refered from the app should pass; reached=%v status=%d", *reached, rec.Code)
	}
}

func TestRequireSameOriginRejectsRefererPrefixLookalike(t *testing.T) {
	h, reached := guarded(t)

	// http://localhost:3000.evil.example starts with the app URL as a string
	// but is a different site.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Referer", appBaseURL+".evil.example/login")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if *reached {
		t.Error("handler must not run for a look-alike Referer host")
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestRequireSameOriginIgnoresSafeMethods(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		h, reached := guarded(t)
		req := httptest.NewRequest(method, "/api/v1/me", nil)
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if !*reached {
			t.Errorf("%s must pass the origin guard regardless of Origin", method)
		}
	}
}
