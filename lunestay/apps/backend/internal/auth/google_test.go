package auth_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/auth"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

// fakeGoogle stands in for Google. The real provider is exercised against
// Google itself; what needs testing here is the account matching, which is
// where a mistake silently hands an account to the wrong person.
type fakeGoogle struct {
	identity auth.GoogleIdentity
	err      error
	lastCode string
}

func (f *fakeGoogle) AuthURL(state, _ string) string {
	return "https://accounts.google.example/o/oauth2/v2/auth?state=" + url.QueryEscape(state)
}

func (f *fakeGoogle) Exchange(_ context.Context, code, _ string) (auth.GoogleIdentity, error) {
	f.lastCode = code
	return f.identity, f.err
}

// googleSignIn drives a full start+callback round trip and returns the
// callback's response.
func googleSignIn(t *testing.T, c *apitest.Client, next string) apitest.Response {
	t.Helper()

	path := "/api/v1/auth/google/start"
	if next != "" {
		path += "?next=" + url.QueryEscape(next)
	}
	start := c.Get(path)
	if start.Status != http.StatusFound {
		t.Fatalf("google start: %d %s", start.Status, start.Raw)
	}

	location, err := url.Parse(start.Headers.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	state := location.Query().Get("state")
	if state == "" {
		t.Fatal("the redirect to Google carried no state")
	}

	return c.Get("/api/v1/auth/google/callback?code=test-code&state=" + url.QueryEscape(state))
}

func TestGoogleCreatesVerifiedUser(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-1", Email: "new@example.com", EmailVerified: true,
		GivenName: "Ann", FamilyName: "Mwangi", Picture: "https://pic.example/ann.jpg",
	}})

	c := api.NewClient()
	resp := googleSignIn(t, c, "")
	if resp.Status != http.StatusFound {
		t.Fatalf("callback status = %d, want 302; body %s", resp.Status, resp.Raw)
	}
	if got := resp.Headers.Get("Location"); got != apitest.AppBaseURL+"/" {
		t.Errorf("Location = %q, want %q", got, apitest.AppBaseURL+"/")
	}

	me := c.Get("/api/v1/me")
	if me.Status != http.StatusOK {
		t.Fatalf("GET /me = %d, want 200; body %s", me.Status, me.Raw)
	}
	if me.Body["email_verified"] != true {
		t.Error("a Google account arrives already verified")
	}
	if me.Body["first_name"] != "Ann" {
		t.Errorf("first_name = %v, want Ann", me.Body["first_name"])
	}
	if me.Body["avatar_url"] != "https://pic.example/ann.jpg" {
		t.Errorf("avatar_url = %v, want Google's picture", me.Body["avatar_url"])
	}

	var hash *string
	err := api.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE lower(email) = 'new@example.com'`).Scan(&hash)
	if err != nil {
		t.Fatalf("read password_hash: %v", err)
	}
	if hash != nil {
		t.Error("a Google-only user must have no password hash")
	}
}

func TestGoogleLinksVerifiedLocalAccount(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-2", Email: "ann@example.com", EmailVerified: true,
		GivenName: "Ann", FamilyName: "Mwangi",
	}})
	api.SignupAndVerify("ann@example.com")

	resp := googleSignIn(t, api.NewClient(), "")
	if resp.Status != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", resp.Status)
	}
	if n := api.CountUsers(); n != 1 {
		t.Errorf("linking must not create a second user; got %d", n)
	}

	// The account was already proven, so the password still works.
	login := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "ann@example.com", "password": "correct horse battery",
	})
	if login.Status != http.StatusOK {
		t.Errorf("the existing password should still work; got %d %s", login.Status, login.Raw)
	}
}

// The pre-account takeover case: someone registered an address they do not
// own, with a password they know, and never verified it. When the real owner
// arrives through Google, the squatter's password and sessions must go.
func TestGooglePreAccountTakeoverIsBlocked(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-3", Email: "victim@example.com", EmailVerified: true,
		GivenName: "Ann", FamilyName: "Mwangi",
	}})

	// The squatter signs up and logs in without ever verifying.
	squatter := api.NewClient()
	squatter.Post("/api/v1/auth/signup", apitest.SignupPayload("victim@example.com"))
	if resp := squatter.Post("/api/v1/auth/login", map[string]any{
		"email": "victim@example.com", "password": "correct horse battery",
	}); resp.Status != http.StatusOK {
		t.Fatalf("squatter login: %d %s", resp.Status, resp.Raw)
	}

	if resp := googleSignIn(t, api.NewClient(), ""); resp.Status != http.StatusFound {
		t.Fatalf("google callback: %d %s", resp.Status, resp.Raw)
	}

	if resp := squatter.Get("/api/v1/me"); resp.Status != http.StatusUnauthorized {
		t.Errorf("the squatter's session must be revoked; got %d", resp.Status)
	}
	if resp := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "victim@example.com", "password": "correct horse battery",
	}); resp.Status != http.StatusUnauthorized {
		t.Errorf("the squatter's password must stop working; got %d %s", resp.Status, resp.Raw)
	}

	var hash *string
	if err := api.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE lower(email) = 'victim@example.com'`).Scan(&hash); err != nil {
		t.Fatalf("read password_hash: %v", err)
	}
	if hash != nil {
		t.Error("the unverified password must be cleared")
	}
	if n := api.CountUsers(); n != 1 {
		t.Errorf("want 1 user, got %d", n)
	}
}

func TestGoogleUnverifiedEmailIsRejected(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-4", Email: "unproven@example.com", EmailVerified: false,
		GivenName: "Ann", FamilyName: "Mwangi",
	}})

	resp := googleSignIn(t, api.NewClient(), "")
	if resp.Status != http.StatusFound {
		t.Fatalf("status = %d, want a redirect", resp.Status)
	}
	if got := resp.Headers.Get("Location"); !strings.Contains(got, "error=google_email_unverified") {
		t.Errorf("Location = %q, want the google_email_unverified error", got)
	}
	if n := api.CountUsers(); n != 0 {
		t.Errorf("no account should be created; got %d", n)
	}
}

func TestGoogleCallbackRejectsBadState(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-5", Email: "x@example.com", EmailVerified: true, GivenName: "Ann",
	}})

	c := api.NewClient()
	if start := c.Get("/api/v1/auth/google/start"); start.Status != http.StatusFound {
		t.Fatalf("start: %d", start.Status)
	}

	resp := c.Get("/api/v1/auth/google/callback?code=test-code&state=not-the-state")
	if resp.Status != http.StatusFound {
		t.Fatalf("status = %d, want a redirect", resp.Status)
	}
	if got := resp.Headers.Get("Location"); !strings.Contains(got, "error=oauth_state") {
		t.Errorf("Location = %q, want the oauth_state error", got)
	}
	if n := api.CountUsers(); n != 0 {
		t.Errorf("a forged callback must create nothing; got %d", n)
	}
}

func TestGoogleNextParamCannotRedirectOffSite(t *testing.T) {
	for _, next := range []string{"//evil.example", "https://evil.example/x", "/\\evil.example"} {
		api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
			Sub: "google-sub-6", Email: "next@example.com", EmailVerified: true, GivenName: "Ann",
		}})

		resp := googleSignIn(t, api.NewClient(), next)
		if resp.Status != http.StatusFound {
			t.Fatalf("next=%q: status %d", next, resp.Status)
		}
		if got := resp.Headers.Get("Location"); got != apitest.AppBaseURL+"/" {
			t.Errorf("next=%q sent the browser to %q, want %q", next, got, apitest.AppBaseURL+"/")
		}
	}
}

func TestGoogleNextParamKeepsRelativePaths(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-7", Email: "next2@example.com", EmailVerified: true, GivenName: "Ann",
	}})

	resp := googleSignIn(t, api.NewClient(), "/account")
	if got := resp.Headers.Get("Location"); got != apitest.AppBaseURL+"/account" {
		t.Errorf("Location = %q, want %q", got, apitest.AppBaseURL+"/account")
	}
}

func TestGoogleOnlyUserCanSetPasswordViaReset(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-8", Email: "goog@example.com", EmailVerified: true,
		GivenName: "Ann", FamilyName: "Mwangi",
	}})

	if resp := googleSignIn(t, api.NewClient(), ""); resp.Status != http.StatusFound {
		t.Fatalf("google sign-in: %d", resp.Status)
	}

	// No password yet, so a password login fails.
	if resp := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "goog@example.com", "password": "correct horse battery",
	}); resp.Status != http.StatusUnauthorized {
		t.Fatalf("a Google-only user has no password; got %d", resp.Status)
	}

	api.NewClient().Post("/api/v1/auth/forgot-password", map[string]any{"email": "goog@example.com"})
	token := api.TokenFromMail("goog@example.com")

	if resp := api.NewClient().Post("/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "a brand new password",
	}); resp.Status != http.StatusOK {
		t.Fatalf("reset: %d %s", resp.Status, resp.Raw)
	}

	if resp := api.NewClient().Post("/api/v1/auth/login", map[string]any{
		"email": "goog@example.com", "password": "a brand new password",
	}); resp.Status != http.StatusOK {
		t.Errorf("the new password should work; got %d %s", resp.Status, resp.Raw)
	}
}

func TestGoogleSecondSignInMatchesBySub(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-9", Email: "same@example.com", EmailVerified: true, GivenName: "Ann",
	}})

	if resp := googleSignIn(t, api.NewClient(), ""); resp.Status != http.StatusFound {
		t.Fatalf("first sign-in: %d", resp.Status)
	}
	if resp := googleSignIn(t, api.NewClient(), ""); resp.Status != http.StatusFound {
		t.Fatalf("second sign-in: %d", resp.Status)
	}
	if n := api.CountUsers(); n != 1 {
		t.Errorf("signing in twice must not create two users; got %d", n)
	}
}

func TestGoogleRoutesAreOffWhenNotConfigured(t *testing.T) {
	api := apitest.New(t)

	resp := api.NewClient().Get("/api/v1/auth/google/start")
	if resp.Status != http.StatusNotFound || resp.ErrCode() != "google_disabled" {
		t.Errorf("got %d %s, want 404 google_disabled", resp.Status, resp.Raw)
	}
}

func TestProvidersReportsGoogleOn(t *testing.T) {
	api := apitest.NewWithGoogle(t, &fakeGoogle{})

	resp := api.NewClient().Get("/api/v1/auth/providers")
	if resp.Body["google"] != true {
		t.Errorf("google = %v, want true when configured", resp.Body["google"])
	}
}

// Google's names go straight into VARCHAR(100) columns. A name longer than
// that is not a strange edge case - plenty of people have long legal names,
// and Google will hand one over - and it turned a sign-in into a 500 and a
// redirect to /login?error=internal_error, with no way for that person to
// ever get in.
func TestGoogleAcceptsAVeryLongName(t *testing.T) {
	long := strings.Repeat("Nyambura ", 40) // well past 100 characters
	api := apitest.NewWithGoogle(t, &fakeGoogle{identity: auth.GoogleIdentity{
		Sub: "google-sub-long", Email: "long@example.com", EmailVerified: true,
		GivenName: long, FamilyName: long,
	}})

	resp := googleSignIn(t, api.NewClient(), "")
	if resp.Status != http.StatusFound {
		t.Fatalf("callback status = %d, want 302; body %s", resp.Status, resp.Raw)
	}
	if got := resp.Headers.Get("Location"); got != apitest.AppBaseURL+"/" {
		t.Errorf("Location = %q, want the signed-in home page", got)
	}
	if n := api.CountUsers(); n != 1 {
		t.Errorf("want 1 user, got %d", n)
	}
}
