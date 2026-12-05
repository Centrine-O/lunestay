package httpx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

// loaderFor serves one user, whatever id is asked for.
func loaderFor(user httpx.CurrentUser) httpx.UserLoader {
	return func(_ context.Context, _ int64) (httpx.CurrentUser, error) {
		return user, nil
	}
}

// protect builds a handler guarded by LoadSession plus the given guards.
func protect(store *session.Store, load httpx.UserLoader, guards ...func(http.Handler) http.Handler) http.Handler {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := httpx.UserFrom(r.Context())
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": user.ID})
	})
	for i := len(guards) - 1; i >= 0; i-- {
		h = guards[i](h)
	}
	return httpx.LoadSession(store, load, false)(h)
}

func requestWithSession(t *testing.T, store *session.Store, userID int64) *http.Request {
	t.Helper()
	token, err := store.Create(context.Background(), userID)
	if err != nil {
		t.Fatalf("Create session: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: httpx.SessionCookieName, Value: token})
	return req
}

func TestRequireUserAllowsActiveUser(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	user := httpx.CurrentUser{ID: 1, Role: "user", Status: "active", EmailVerified: true}

	h := protect(store, loaderFor(user), httpx.RequireUser)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 1))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
}

func TestRequireUserRejectsAnonymous(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	user := httpx.CurrentUser{ID: 1, Role: "user", Status: "active"}

	h := protect(store, loaderFor(user), httpx.RequireUser)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "unauthenticated") {
		t.Errorf("body should carry code unauthenticated; got %s", rec.Body.String())
	}
}

// Review Focus 3: suspension takes effect on the next request, even though
// the Redis session is still there.
func TestRequireUserRejectsSuspendedUserWithLiveSession(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	suspended := httpx.CurrentUser{ID: 2, Role: "user", Status: "suspended", EmailVerified: true}

	h := protect(store, loaderFor(suspended), httpx.RequireUser)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 2))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 for a suspended user", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "unauthenticated") {
		t.Errorf("body should carry code unauthenticated; got %s", rec.Body.String())
	}
}

func TestRequireVerifiedRejectsUnverifiedUser(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	unverified := httpx.CurrentUser{ID: 3, Role: "user", Status: "active", EmailVerified: false}

	h := protect(store, loaderFor(unverified), httpx.RequireUser, httpx.RequireVerified)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 3))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "email_not_verified") {
		t.Errorf("body should carry code email_not_verified; got %s", rec.Body.String())
	}
}

func TestRequireAdmin(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)

	plain := httpx.CurrentUser{ID: 4, Role: "user", Status: "active", EmailVerified: true}
	h := protect(store, loaderFor(plain), httpx.RequireUser, httpx.RequireAdmin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 4))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for a non-admin", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "forbidden") {
		t.Errorf("body should carry code forbidden; got %s", rec.Body.String())
	}

	admin := httpx.CurrentUser{ID: 5, Role: "admin", Status: "active", EmailVerified: true}
	h = protect(store, loaderFor(admin), httpx.RequireUser, httpx.RequireAdmin)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 5))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for an admin; body %s", rec.Code, rec.Body.String())
	}
}

func TestRequireHostRejectsAnonymous(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	host := httpx.CurrentUser{ID: 6, Role: "user", Status: "active", EmailVerified: true, IsHost: true}

	h := protect(store, loaderFor(host), httpx.RequireHost)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/listings", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "unauthenticated") {
		t.Errorf("body should carry code unauthenticated; got %s", rec.Body.String())
	}
}

// Becoming a host is a deliberate step someone takes on their account page.
// Listing a place does not quietly make them one, so the refusal has to say
// what to do about it.
func TestRequireHostRejectsNonHost(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	guest := httpx.CurrentUser{ID: 7, Role: "user", Status: "active", EmailVerified: true, IsHost: false}

	h := protect(store, loaderFor(guest), httpx.RequireHost)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 7))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for a non-host", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "not_a_host") {
		t.Errorf("body should carry code not_a_host; got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "You need to become a host first.") {
		t.Errorf("body should say what to do; got %s", rec.Body.String())
	}
}

// An unverified host is told to verify, not that they are not a host: the
// first is actionable and the second is a lie.
func TestRequireHostRejectsUnverifiedHost(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	unverified := httpx.CurrentUser{ID: 8, Role: "user", Status: "active", EmailVerified: false, IsHost: true}

	h := protect(store, loaderFor(unverified), httpx.RequireHost)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 8))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "email_not_verified") {
		t.Errorf("body should carry code email_not_verified; got %s", rec.Body.String())
	}
}

func TestRequireHostAllowsVerifiedHost(t *testing.T) {
	store := session.NewStore(testutil.Redis(t), time.Now)
	host := httpx.CurrentUser{ID: 9, Role: "user", Status: "active", EmailVerified: true, IsHost: true}

	h := protect(store, loaderFor(host), httpx.RequireHost)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, requestWithSession(t, store, 9))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.SetSessionCookie(rec, "token-value", true)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != httpx.SessionCookieName {
		t.Errorf("name = %q, want %q", c.Name, httpx.SessionCookieName)
	}
	if !c.HttpOnly {
		t.Error("the session cookie must be HttpOnly")
	}
	if !c.Secure {
		t.Error("the session cookie must be Secure in production")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", c.SameSite)
	}
	if c.Domain != "" {
		t.Errorf("Domain = %q, want empty so the cookie stays host-only", c.Domain)
	}
	if c.Path != "/" {
		t.Errorf("Path = %q, want /", c.Path)
	}
}

func TestClearSessionCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.ClearSessionCookie(rec, false)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	if cookies[0].MaxAge >= 0 {
		t.Errorf("MaxAge = %d, want a negative value to delete the cookie", cookies[0].MaxAge)
	}
	if cookies[0].Value != "" {
		t.Errorf("value = %q, want empty", cookies[0].Value)
	}
}

// The server slides a session's TTL on use, but the cookie carried a fixed
// Max-Age from the moment it was issued. Someone who visits every day was
// therefore logged out on day 30 by their own browser, while the server still
// held a live session. The cookie has to slide with it.
func TestLoadSessionRefreshesTheCookie(t *testing.T) {
	ctx := context.Background()
	rdb := testutil.Redis(t)

	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	store := session.NewStore(rdb, func() time.Time { return now })

	token, err := store.Create(ctx, 1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	handler := httpx.LoadSession(store, loaderFor(httpx.CurrentUser{ID: 1, Status: "active"}), false)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	// A day later, well past the refresh interval.
	now = now.Add(24 * time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: httpx.SessionCookieName, Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var refreshed *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpx.SessionCookieName {
			refreshed = c
		}
	}
	if refreshed == nil {
		t.Fatal("no session cookie was re-sent, so the browser still expires it 30 days after it was first issued")
	}
	if refreshed.Value != token {
		t.Errorf("the refreshed cookie changed the token")
	}
	if refreshed.MaxAge <= 0 {
		t.Errorf("Max-Age = %d, want the full TTL again", refreshed.MaxAge)
	}
}
