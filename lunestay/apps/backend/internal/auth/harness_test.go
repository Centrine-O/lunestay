package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Centrine-O/lunestay/apps/backend/internal/auth"
	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/mail"
	"github.com/Centrine-O/lunestay/apps/backend/internal/server"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

const appBaseURL = "http://localhost:3000"

// clock is a hand-wound time source shared by the service under test.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// api is a running server plus everything a test needs to drive it.
type api struct {
	t      *testing.T
	server *httptest.Server
	mailer *mail.Memory
	clock  *clock
	pool   *pgxpool.Pool
	q      *sqlc.Queries
}

// newAPI starts the real router against the real database, with Google off.
func newAPI(t *testing.T) *api {
	t.Helper()
	return newAPIWithGoogle(t, nil)
}

// newAPIWithGoogle starts the router with a Google provider wired in.
// Passing nil leaves Google unconfigured, as it is in development.
func newAPIWithGoogle(t *testing.T, google auth.GoogleProvider) *api {
	t.Helper()

	pool := testutil.DB(t)
	c := &clock{t: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	mailer := &mail.Memory{}

	cfg := config.Config{
		Env:        "test",
		AppBaseURL: appBaseURL,
		MailFrom:   "Lunestay <no-reply@lunestay.local>",
	}
	if google != nil {
		cfg.GoogleClientID = "test-client-id"
		cfg.GoogleClientSecret = "test-client-secret"
	}

	handler := server.New(server.Deps{
		Config: cfg,
		DB:     pool,
		Redis:  testutil.Redis(t),
		Mailer: mailer,
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    c.now,
		Google: google,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return &api{t: t, server: srv, mailer: mailer, clock: c, pool: pool, q: sqlc.New(pool)}
}

// client is one browser: its own cookie jar, its own session.
type client struct {
	api  *api
	http *http.Client
}

func (a *api) newClient() *client {
	a.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		a.t.Fatalf("cookiejar: %v", err)
	}
	return &client{api: a, http: &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// response is a decoded API reply.
type response struct {
	Status  int
	Body    map[string]any
	Raw     string
	Headers http.Header
	Cookies []*http.Cookie
}

// errCode returns the envelope's error code, or "".
func (r response) errCode() string {
	errObj, ok := r.Body["error"].(map[string]any)
	if !ok {
		return ""
	}
	code, _ := errObj["code"].(string)
	return code
}

// errField returns the message for one field of a validation error.
func (r response) errField(name string) string {
	errObj, ok := r.Body["error"].(map[string]any)
	if !ok {
		return ""
	}
	fields, ok := errObj["fields"].(map[string]any)
	if !ok {
		return ""
	}
	msg, _ := fields[name].(string)
	return msg
}

// sessionCookie returns the session cookie this response set, if any.
func (r response) sessionCookie() *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == httpx.SessionCookieName {
			return c
		}
	}
	return nil
}

func (c *client) post(path string, body any) response {
	c.api.t.Helper()
	return c.do(http.MethodPost, path, body)
}

func (c *client) get(path string) response {
	c.api.t.Helper()
	return c.do(http.MethodGet, path, nil)
}

// postWithOrigin posts to an absolute URL with an exact Origin header, which
// is how a cross-site request is simulated. An empty origin sends none.
func (c *client) postWithOrigin(url string, body any, origin string) response {
	c.api.t.Helper()

	encoded, err := json.Marshal(body)
	if err != nil {
		c.api.t.Fatalf("encode request body: %v", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		c.api.t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		c.api.t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	out := response{Status: resp.StatusCode, Raw: string(raw), Headers: resp.Header, Cookies: resp.Cookies()}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

func (c *client) do(method, path string, body any) response {
	c.api.t.Helper()

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.api.t.Fatalf("encode request body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(context.Background(), method, c.api.server.URL+path, reader)
	if err != nil {
		c.api.t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// A real browser on the app's own origin sends this.
	req.Header.Set("Origin", appBaseURL)

	resp, err := c.http.Do(req)
	if err != nil {
		c.api.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		c.api.t.Fatalf("read body: %v", err)
	}

	out := response{
		Status:  resp.StatusCode,
		Raw:     string(raw),
		Headers: resp.Header,
		Cookies: resp.Cookies(),
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

// signupPayload is the standard new-account request.
func signupPayload(email string) map[string]any {
	return map[string]any{
		"email":      email,
		"password":   "correct horse battery",
		"first_name": "Ann",
		"last_name":  "Mwangi",
	}
}

var tokenRE = regexp.MustCompile(`token=([A-Za-z0-9_\-]+)`)

// tokenFromMail pulls the token out of the most recent mail to an address,
// the same way a person clicking the link would.
func (a *api) tokenFromMail(to string) string {
	a.t.Helper()
	msg, ok := a.mailer.Last(to)
	if !ok {
		a.t.Fatalf("no mail was sent to %s", to)
	}
	match := tokenRE.FindStringSubmatch(msg.HTML)
	if match == nil {
		a.t.Fatalf("no token link in the mail to %s:\n%s", to, msg.HTML)
	}
	return match[1]
}

// lastSubject returns the subject of the most recent mail to an address.
func (a *api) lastSubject(to string) string {
	a.t.Helper()
	msg, ok := a.mailer.Last(to)
	if !ok {
		a.t.Fatalf("no mail was sent to %s", to)
	}
	return msg.Subject
}

// countUsers returns how many rows the users table holds.
func (a *api) countUsers() int {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&n); err != nil {
		a.t.Fatalf("count users: %v", err)
	}
	return n
}

// exec runs a statement against the test database.
func (a *api) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("exec %s: %v", sql, err)
	}
}

// signupAndVerify takes an address all the way to a verified, logged-in
// client, which most tests need as their starting point.
func (a *api) signupAndVerify(email string) *client {
	a.t.Helper()

	c := a.newClient()
	if resp := c.post("/api/v1/auth/signup", signupPayload(email)); resp.Status != http.StatusAccepted {
		a.t.Fatalf("signup %s: status %d body %s", email, resp.Status, resp.Raw)
	}
	token := a.tokenFromMail(strings.TrimSpace(strings.ToLower(email)))

	resp := c.post("/api/v1/auth/verify-email", map[string]any{"token": token})
	if resp.Status != http.StatusOK {
		a.t.Fatalf("verify %s: status %d body %s", email, resp.Status, resp.Raw)
	}
	return c
}
