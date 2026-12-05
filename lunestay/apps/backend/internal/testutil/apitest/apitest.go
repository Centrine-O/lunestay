package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Centrine-O/lunestay/apps/backend/internal/auth"
	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/mail"
	"github.com/Centrine-O/lunestay/apps/backend/internal/server"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

const AppBaseURL = "http://localhost:3000"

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
type API struct {
	t      *testing.T
	server *httptest.Server
	Mailer *mail.Memory
	clock  *clock
	Pool   *pgxpool.Pool
	// Redis is exposed so a test can take it away mid-flow and assert on
	// what the service does when the session store is unreachable.
	Redis *redis.Client
	q     *sqlc.Queries
}

// newAPI starts the real router against the real database, with Google off.
func New(t *testing.T) *API {
	t.Helper()
	return NewWithGoogle(t, nil)
}

// newAPIWithGoogle starts the router with a Google provider wired in.
// Passing nil leaves Google unconfigured, as it is in development.
func NewWithGoogle(t *testing.T, google auth.GoogleProvider) *API {
	t.Helper()

	pool := testutil.DB(t)
	rdb := testutil.Redis(t)
	c := &clock{t: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	mailer := &mail.Memory{}

	cfg := config.Config{
		Env:        "test",
		AppBaseURL: AppBaseURL,
		MailFrom:   "Lunestay <no-reply@lunestay.local>",
	}
	if google != nil {
		cfg.GoogleClientID = "test-client-id"
		cfg.GoogleClientSecret = "test-client-secret"
	}

	store, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatalf("photo storage: %v", err)
	}

	handler := server.New(server.Deps{
		Config:  cfg,
		DB:      pool,
		Redis:   rdb,
		Mailer:  mailer,
		Log:     testLogger(),
		Now:     c.now,
		Google:  google,
		Storage: store,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return &API{t: t, server: srv, Mailer: mailer, clock: c, Pool: pool, Redis: rdb, q: sqlc.New(pool)}
}

// client is one browser: its own cookie jar, its own session.
type Client struct {
	api  *API
	http *http.Client
}

func (a *API) NewClient() *Client {
	a.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		a.t.Fatalf("cookiejar: %v", err)
	}
	return &Client{api: a, http: &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// response is a decoded API reply.
type Response struct {
	Status  int
	Body    map[string]any
	Raw     string
	Headers http.Header
	Cookies []*http.Cookie
}

// errCode returns the envelope's error code, or "".
func (r Response) ErrCode() string {
	errObj, ok := r.Body["error"].(map[string]any)
	if !ok {
		return ""
	}
	code, _ := errObj["code"].(string)
	return code
}

// errField returns the message for one field of a validation error.
func (r Response) ErrField(name string) string {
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
func (r Response) SessionCookie() *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == httpx.SessionCookieName {
			return c
		}
	}
	return nil
}

func (c *Client) Post(path string, body any) Response {
	c.api.t.Helper()
	return c.do(http.MethodPost, path, body)
}

// Patch sends a PATCH request.
func (c *Client) Patch(path string, body any) Response {
	c.api.t.Helper()
	return c.do(http.MethodPatch, path, body)
}

func (c *Client) Get(path string) Response {
	c.api.t.Helper()
	return c.do(http.MethodGet, path, nil)
}

// Put sends a PUT request.
func (c *Client) Put(path string, body any) Response {
	c.api.t.Helper()
	return c.do(http.MethodPut, path, body)
}

// PostFile sends one file as multipart/form-data, the way a browser does.
func (c *Client) PostFile(path, field, filename string, content []byte) Response {
	c.api.t.Helper()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(field, filename)
	if err != nil {
		c.api.t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		c.api.t.Fatalf("write form file: %v", err)
	}
	if err := form.Close(); err != nil {
		c.api.t.Fatalf("close form: %v", err)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		c.api.server.URL+path, &body)
	if err != nil {
		c.api.t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Origin", AppBaseURL)

	resp, err := c.http.Do(req)
	if err != nil {
		c.api.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	out := Response{Status: resp.StatusCode, Raw: string(raw), Headers: resp.Header, Cookies: resp.Cookies()}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

// Delete sends a DELETE request.
func (c *Client) Delete(path string) Response {
	c.api.t.Helper()
	return c.do(http.MethodDelete, path, nil)
}

// postWithOrigin posts to an absolute URL with an exact Origin header, which
// is how a cross-site request is simulated. An empty origin sends none.
func (c *Client) PostWithOrigin(url string, body any, origin string) Response {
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
	out := Response{Status: resp.StatusCode, Raw: string(raw), Headers: resp.Header, Cookies: resp.Cookies()}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

func (c *Client) do(method, path string, body any) Response {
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
	req.Header.Set("Origin", AppBaseURL)

	resp, err := c.http.Do(req)
	if err != nil {
		c.api.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		c.api.t.Fatalf("read body: %v", err)
	}

	out := Response{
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

// Password is the password every test account is created with.
const Password = "correct horse battery"

// SignupPayload is the standard new-account request.
func SignupPayload(email string) map[string]any {
	return map[string]any{
		"email":      email,
		"password":   Password,
		"first_name": "Ann",
		"last_name":  "Mwangi",
	}
}

var tokenRE = regexp.MustCompile(`token=([A-Za-z0-9_\-]+)`)

// tokenFromMail pulls the token out of the most recent mail to an address,
// the same way a person clicking the link would.
func (a *API) TokenFromMail(to string) string {
	a.t.Helper()
	msg, ok := a.Mailer.Last(to)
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
func (a *API) LastSubject(to string) string {
	a.t.Helper()
	msg, ok := a.Mailer.Last(to)
	if !ok {
		a.t.Fatalf("no mail was sent to %s", to)
	}
	return msg.Subject
}

// countUsers returns how many rows the users table holds.
func (a *API) CountUsers() int {
	a.t.Helper()
	var n int
	if err := a.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&n); err != nil {
		a.t.Fatalf("count users: %v", err)
	}
	return n
}

// exec runs a statement against the test database.
func (a *API) Exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.Pool.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("exec %s: %v", sql, err)
	}
}

// signupAndVerify takes an address all the way to a verified, logged-in
// client, which most tests need as their starting point.
func (a *API) SignupAndVerify(email string) *Client {
	a.t.Helper()

	c := a.NewClient()
	if resp := c.Post("/api/v1/auth/signup", SignupPayload(email)); resp.Status != http.StatusAccepted {
		a.t.Fatalf("signup %s: status %d body %s", email, resp.Status, resp.Raw)
	}
	token := a.TokenFromMail(strings.TrimSpace(strings.ToLower(email)))

	resp := c.Post("/api/v1/auth/verify-email", map[string]any{"token": token})
	if resp.Status != http.StatusOK {
		a.t.Fatalf("verify %s: status %d body %s", email, resp.Status, resp.Raw)
	}
	return c
}

// Advance moves the server's clock forward, which is how token expiry and
// rate-limit windows are tested without waiting.
func (a *API) Advance(d time.Duration) { a.clock.advance(d) }

// Queries gives tests type-safe access to the same database the server uses.
func (a *API) Queries() *sqlc.Queries { return a.q }

// URL returns the running server's base URL, for tests that need to build a
// request by hand.
func (a *API) URL() string { return a.server.URL }

// testLogger discards server logs unless LUNESTAY_TEST_LOG is set, which is
// how an unexpected 500 in a test is traced back to its cause.
func testLogger() *slog.Logger {
	if os.Getenv("LUNESTAY_TEST_LOG") != "" {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
