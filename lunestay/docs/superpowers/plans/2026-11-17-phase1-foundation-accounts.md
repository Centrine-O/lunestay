# Phase 1 — Foundation & Accounts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn Lunestay into a running system where people can sign up (email+password or Google), verify email, log in/out, reset passwords, edit profiles, become hosts, and be suspended by an admin — Go API + Next.js frontend + real CI.

**Architecture:** One Go service (`apps/backend`, chi + pgx/sqlc + goose) with server-side Redis sessions in a host-only cookie. Next.js (`apps/frontend`) owns the only browser-facing origin and rewrites `/api/*` to Go; server components call Go directly with the cookie forwarded. Email goes through a `Mailer` interface (Mailpit in dev).

**Tech Stack:** Go 1.23, chi v5, pgx v5, sqlc, goose v3, go-redis v9, x/crypto/bcrypt, x/oauth2 + coreos/go-oidc v3; Next.js 16, React 19, Tailwind v4, shadcn/ui, React Hook Form + Zod, Playwright; Postgres 16 + PostGIS, Redis 7, Mailpit; GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-17-phase1-foundation-accounts-design.md` — read it before starting any task.

## Global Constraints

- Go module path: `github.com/Centrine-O/lunestay/apps/backend`; `go` directive `1.23` (pin dependency versions that still support Go 1.23).
- All API routes under `/api/v1` except `GET /healthz`, `GET /readyz`.
- Error envelope: `{"error":{"code":"<stable_snake_case>","message":"<human text>","fields":{"<field>":"<msg>"}}}` (`fields` omitted when empty).
- Session cookie name `lunestay_session`; `HttpOnly`, `SameSite=Lax`, `Path=/`, no `Domain`, `Secure` when `APP_ENV=production`; 30-day sliding TTL refreshed at most once per hour.
- Passwords: bcrypt cost 12; min length 10; max 72 bytes (bcrypt limit) → `password_too_long`.
- Emails stored `lower(trim(email))`.
- Token TTLs: verify_email 24h, reset_password 1h; single-use; only SHA-256 hashes stored.
- Rate limits: login 10/15min per IP+email; signup 5/hour per IP; forgot-password and resend-verification 3/hour per email. 429 + `Retry-After` seconds, code `rate_limited`.
- Never log passwords, raw tokens, session tokens, or cookies.
- Env vars (all in `.env.example`): `APP_ENV` (development|test|production), `HTTP_ADDR` (default `:8080`), `DATABASE_URL`, `REDIS_URL`, `APP_BASE_URL` (e.g. `http://localhost:3000`), `TRUSTED_PROXIES` (comma CIDRs), `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `MAIL_FROM`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `TEST_DATABASE_URL`, `TEST_REDIS_URL`; frontend: `API_INTERNAL_URL` (e.g. `http://localhost:8080`).
- Google is optional in dev: if `GOOGLE_CLIENT_ID` is empty the Google routes return 404 `google_disabled` and the button is hidden (`GET /api/v1/auth/providers` → `{"google":bool}`).
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Test Environment (user constraint, 2026-11-17)

- **No Docker or system software is installed locally.** Postgres+PostGIS, Redis and Mailpit exist only as GitHub Actions service containers.
- Locally: `go test ./...` runs unit tests; any test needing Postgres calls `testutil.DB(t)`, which `t.Skip`s when `TEST_DATABASE_URL` is unset. Redis-backed code is tested with `github.com/alicebob/miniredis/v2` (`testutil.Redis(t)` returns a client on a fresh miniredis; when `TEST_REDIS_URL` is set it uses real Redis instead).
- Every task's "run → PASS" step means: local unit tests pass **and** after `git push origin phase1-foundation`, the CI run for that commit is green (`/tmp/claude-1000/-home-centrine-2025-projects-lunestay-lunestay/5aafbfc5-acca-41a3-99fc-b1db47e58894/scratchpad/ci-wait.sh $(git rev-parse HEAD)` (gh CLI is not installed; this polls the GitHub API)). A DB test that only skipped locally is not verified until CI is green.
- The CI workflow (backend + frontend jobs) is created in **Task 1**; Task 13 adds the e2e job.

## Review Focus

1. **Email case/whitespace:** `"  Ann@Example.COM "` signs up, then `ann@example.com` logs in and a second signup with `ANN@example.com` gets the same 202 (no duplicate row). → test in Task 7.
2. **Reused/expired tokens:** a verify or reset link clicked twice, or after expiry, returns 400 `invalid_token` and changes nothing. → tests in Task 7.
3. **Suspended mid-session:** a suspended user's next request with an old cookie gets 401 `unauthenticated`, even if the Redis session somehow still exists. → test in Task 5.
4. **Spoofed `X-Forwarded-For`:** a request from an untrusted address with `X-Forwarded-For: 1.2.3.4` is rate-limited by its socket IP, not 1.2.3.4. → test in Task 5.
5. **Cross-site POST:** a POST with `Origin: https://evil.example` returns 403 `bad_origin`; a POST with neither Origin nor Referer also returns 403. → test in Task 4.

---

## File Map

```
docker-compose.yml               (modify) drop opensearch, add mailpit
.env.example                     (create)
Makefile                         (create) up, down, migrate, dev, test, sqlc, admin
turbo.json                       (modify) "pipeline" → "tasks" (turbo 2)
run-migrations.sh                (delete)
apps/backend/
  go.mod, go.sum
  sqlc.yaml
  cmd/api/main.go                wiring + graceful shutdown
  cmd/admin/main.go              promote | suspend | unsuspend --email
  db/migrations/001..008_*.sql   goose format
  db/queries/users.sql, auth_tokens.sql
  db/embed.go                    //go:embed migrations/*.sql → MigrationsFS
  internal/config/config.go
  internal/db/db.go              pool + Migrate()
  internal/db/sqlc/              generated (committed)
  internal/testutil/testutil.go  DB(t), Redis(t), test server helpers
  internal/httpx/json.go, errors.go, middleware.go, clientip.go, ratelimit.go
  internal/session/store.go
  internal/mail/mailer.go, smtp.go, memory.go, templates/*.html
  internal/auth/service.go, handlers.go, tokens.go, google.go
  internal/users/handlers.go
  internal/admin/handlers.go, service.go
  internal/server/server.go      router assembly (used by main + tests)
apps/frontend/
  next.config.ts                 rewrites /api/:path* → API_INTERNAL_URL
  src/proxy.ts                   redirect /account if no cookie
  src/lib/api.ts                 client + server fetch helpers, ApiError
  src/lib/session.ts             getCurrentUser() for server components
  src/components/site-header.tsx, verify-banner.tsx, ui/* (shadcn)
  src/app/(auth)/signup|login|verify-email|forgot-password|reset-password/page.tsx
  src/app/account/page.tsx, users/[id]/page.tsx, page.tsx, layout.tsx
  e2e/auth.spec.ts, playwright.config.ts
.github/workflows/ci.yml         (rewrite)
README.md, DEVLOG.md             (modify)
```

---

### Task 1: Dev environment and repo hygiene

**Files:**
- Modify: `docker-compose.yml`, `turbo.json`, `.gitignore`, `apps/frontend/package.json`
- Create: `.env.example`, `Makefile`, `apps/backend/go.mod`
- Delete: `run-migrations.sh`, `apps/backend/go1.23.5.linux-amd64.tar.gz` (untracked), `apps/frontend/package-lock.json`
- Move: `apps/backend/main.go` → `apps/backend/cmd/api/main.go` (temporary; rewritten in Task 3)

**Interfaces:**
- Produces: `make up` (compose up -d postgres redis minio mailpit), `make down`, `make migrate` (`go run ./cmd/api migrate` from Task 3 — stub target now), `make dev` (`turbo run dev` + `go run ./cmd/api`), `make test` (`cd apps/backend && go test -p 1 ./...`), `make sqlc`.

- [ ] **Step 1:** docker-compose: remove `opensearch` service and `opensearch_data` volume; add `mailpit` (`axllent/mailpit:latest`, ports `1025:1025`, `8025:8025`). Postgres stays on host port 5433.
- [ ] **Step 2:** Write `.env.example` with every variable in Global Constraints; dev values: `DATABASE_URL=postgres://lunestay:lunestay@localhost:5433/lunestay?sslmode=disable`, `TEST_DATABASE_URL=postgres://lunestay:lunestay@localhost:5433/lunestay_test?sslmode=disable`, `REDIS_URL=redis://localhost:6379/0`, `TEST_REDIS_URL=redis://localhost:6379/15`, `SMTP_HOST=localhost`, `SMTP_PORT=1025`, `MAIL_FROM=Lunestay <no-reply@lunestay.local>`, `TRUSTED_PROXIES=127.0.0.1/32,::1/128`, `APP_BASE_URL=http://localhost:3000`, `API_INTERNAL_URL=http://localhost:8080`.
- [ ] **Step 3:** `make up` also creates `lunestay_test` DB if missing (`docker exec lunestay-postgres psql -U lunestay -tc "SELECT 1 FROM pg_database WHERE datname='lunestay_test'" | grep -q 1 || docker exec lunestay-postgres createdb -U lunestay lunestay_test`).
- [ ] **Step 4:** `turbo.json`: rename `pipeline` → `tasks`; add `check-types` and `test` tasks. Frontend: delete `package-lock.json`, add `"check-types": "tsc --noEmit"`; run `pnpm install` at repo root.
- [ ] **Step 5:** `cd apps/backend && go mod init github.com/Centrine-O/lunestay/apps/backend`; move main.go to `cmd/api/`; delete the tarball and `run-migrations.sh`.
- [ ] **Step 6: Write `.github/workflows/ci.yml`** (replacing the placeholder): triggers on push to any branch + PRs to main.
  - `backend` job (working-directory `apps/backend`): services `postgis/postgis:16-3.4` (env `POSTGRES_USER/PASSWORD=lunestay`, `POSTGRES_DB=lunestay_test`, port 5432, health check `pg_isready`), `redis:7-alpine` (6379), `axllent/mailpit` (1025, 8025); `actions/setup-go` with `go-version-file: apps/backend/go.mod`; `go vet ./...`; `go test -p 1 -race ./...` with env `TEST_DATABASE_URL=postgres://lunestay:lunestay@localhost:5432/lunestay_test?sslmode=disable`, `TEST_REDIS_URL=redis://localhost:6379/15`, `SMTP_TEST_HOST=localhost`.
  - `frontend` job: `pnpm/action-setup` (v9), Node 22 with pnpm cache; `pnpm install --frozen-lockfile`; `pnpm --filter frontend lint`, `check-types`, `build` (add `test` once Task 10 adds Vitest).
- [ ] **Step 7: Verify** — `docker compose config` is not run locally (no Docker). `cd apps/backend && go build ./...` succeeds; `pnpm --filter frontend build` succeeds; push branch; `/tmp/claude-1000/-home-centrine-2025-projects-lunestay-lunestay/5aafbfc5-acca-41a3-99fc-b1db47e58894/scratchpad/ci-wait.sh $(git rev-parse HEAD)` (gh CLI is not installed; this polls the GitHub API) green.
- [ ] **Step 8: Commit** (before the push in Step 7) — `chore: dev environment, go module, pnpm, CI skeleton`.

> Docker is not available locally by user choice — do not install it. Compose/Makefile targets are written for users who have Docker; CI is the verification environment.

---

### Task 2: Goose migrations + 008_auth

**Files:**
- Modify: `apps/backend/db/migrations/001..007_*.sql` (add goose annotations + Down sections)
- Create: `apps/backend/db/migrations/008_auth.sql`, `apps/backend/db/embed.go`, `apps/backend/internal/db/db.go`, `apps/backend/internal/testutil/testutil.go`
- Test: `apps/backend/internal/db/migrate_test.go`

**Interfaces:**
- Produces:
  - `package db` (dir `apps/backend/db`): `var MigrationsFS embed.FS` (`//go:embed migrations/*.sql`).
  - `package db` (dir `internal/db`, import as `dbx`): `func Connect(ctx context.Context, url string) (*pgxpool.Pool, error)`; `func Migrate(ctx context.Context, url string) error` (goose up using MigrationsFS, dialect postgres); `func MigrateDown(ctx context.Context, url string, toVersion int64) error`.
  - `package testutil`: `func DB(t *testing.T) *pgxpool.Pool` — reads `TEST_DATABASE_URL` (skips test with `t.Skip` if unset), runs `Migrate` once per process (`sync.Once`), then `TRUNCATE users, amenities RESTART IDENTITY CASCADE` and returns the pool (closed via `t.Cleanup`). `func Redis(t *testing.T) *redis.Client` — reads `TEST_REDIS_URL`, `FlushDB`, cleanup close.

- [ ] **Step 1: Write failing tests** in `migrate_test.go`:
  - `TestMigrateRoundTrip`: Migrate up; `MigrateDown(…, 0)`; Migrate up again — no errors; `SELECT to_regclass('auth_tokens')` is non-null.
  - `TestUsersConstraints`: insert user with both `password_hash` and `google_sub` NULL → error containing `users_credentials_check`; insert `a@x.com` then `A@x.com` → unique violation (code `23505`); `role='root'` → check violation.
  - `TestAuthTokenHashUnique`: two rows with same `token_hash` → `23505`.
- [ ] **Step 2:** `go test ./internal/db/...` → FAIL (package missing).
- [ ] **Step 3:** Annotate 001–007: `-- +goose Up` at top; wrap the plpgsql function in `-- +goose StatementBegin/StatementEnd`; `-- +goose Down` drops in reverse order (001 Down also drops `update_updated_at_column()`; 002 Down drops `listings` but **not** the extensions). Write `008_auth.sql` exactly per spec "Migrations" section; constraint names `users_credentials_check`, `users_role_check`, `users_status_check`; drop the `users_email_key` constraint and `idx_users_email`, create `UNIQUE INDEX users_email_lower_idx ON users (lower(email))`. Down reverses all of it (set `password_hash` NOT NULL only after deleting rows where it is NULL).
- [ ] **Step 4:** Implement `db.go`, `embed.go`, `testutil.go`; `go test -p 1 ./internal/db/...` → PASS.
- [ ] **Step 5: Commit** — `db: goose migrations and 008_auth`.

---

### Task 3: Config, HTTP basics, health, server wiring

**Files:**
- Create: `internal/config/config.go`, `internal/httpx/json.go`, `internal/httpx/errors.go`, `internal/httpx/middleware.go`, `internal/server/server.go`
- Rewrite: `cmd/api/main.go`
- Test: `internal/config/config_test.go`, `internal/httpx/errors_test.go`, `internal/server/health_test.go`

**Interfaces:**
- Produces:
  - `config.Config{Env, HTTPAddr, DatabaseURL, RedisURL, AppBaseURL string; TrustedProxies []netip.Prefix; SMTP SMTPConfig; MailFrom, GoogleClientID, GoogleClientSecret string}`; `func config.Load(getenv func(string) string) (Config, error)` — error lists **all** missing required vars (`DATABASE_URL`, `REDIS_URL`, `APP_BASE_URL`, `MAIL_FROM`, `SMTP_HOST`); `func (c Config) IsProd() bool`.
  - `httpx.Error{Status int; Code, Message string; Fields map[string]string}` implementing `error`; `func httpx.WriteJSON(w, status int, v any)`; `func httpx.WriteError(w, r, err error)` — `*httpx.Error` written as envelope, anything else logged and written as 500 `internal_error`; `func httpx.DecodeJSON(r, dst any) error` — 1 MiB limit, unknown fields rejected → 400 `invalid_json`.
  - Middleware: `RequestID` (header `X-Request-ID`, generated if absent), `Logger(*slog.Logger)`, `Recover`.
  - `server.Deps{Config; DB *pgxpool.Pool; Redis *redis.Client; Mailer mail.Mailer; Log *slog.Logger; Now func() time.Time; Google auth.GoogleProvider}` (fields used by later tasks; add them as tasks land); `func server.New(d Deps) http.Handler`.
  - `cmd/api`: `api serve` (default) and `api migrate` subcommands; serve does graceful shutdown on SIGINT/SIGTERM with 15s drain.

- [ ] **Step 1: Failing tests:** `TestLoadMissingVars` (empty env → error mentioning all five required names); `TestLoadTrustedProxies` (`"10.0.0.0/8, 127.0.0.1/32"` → 2 prefixes; `"bogus"` → error); `TestWriteErrorEnvelope` (Error{400,"validation_failed","x",{"email":"required"}} → status 400, exact JSON body); `TestWriteErrorUnknown` (plain error → 500 `internal_error`, message does not contain the original error text); `TestHealthz` (200 `{"status":"ok"}`); `TestReadyz` (with testutil DB+Redis → 200; with Redis client pointed at closed port → 503 `{"status":"unavailable"}`).
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement. Logger: `slog.NewJSONHandler` in production, `NewTextHandler` otherwise.
- [ ] **Step 4:** `go test -p 1 ./...` → PASS; `go run ./cmd/api migrate` against dev DB applies 001–008; `go run ./cmd/api` + `curl localhost:8080/readyz` → 200.
- [ ] **Step 5: Commit** — `backend: config, http foundation, health endpoints`.

---

### Task 4: sqlc queries + origin check middleware

**Files:**
- Create: `apps/backend/sqlc.yaml`, `db/queries/users.sql`, `db/queries/auth_tokens.sql`, `internal/db/sqlc/*` (generated), `internal/httpx/origin.go`
- Test: `internal/httpx/origin_test.go`, `internal/db/queries_test.go`

**Interfaces:**
- Produces (sqlc, package `sqlc`, `pgx/v5` driver, `emit_json_tags: true`, `emit_pointers_for_null_types: true`):
  - users: `CreateUser`, `GetUserByID`, `GetUserByEmail` (`WHERE lower(email)=lower($1)`), `GetUserByGoogleSub`, `UpdateProfile(id, first_name, last_name, bio, phone)`, `SetEmailVerified(id, at)`, `SetPasswordHash(id, hash *string)`, `LinkGoogle(id, google_sub, avatar_url)`, `SetHost(id)`, `SetStatus(id, status)`, `SetRole(id, role)`.
  - auth_tokens: `CreateAuthToken(user_id, purpose, token_hash, expires_at)`, `ConsumeAuthToken(token_hash, purpose, now) → (user_id)` — single statement `UPDATE … SET used_at=$now WHERE token_hash=$1 AND purpose=$2 AND used_at IS NULL AND expires_at > $now RETURNING user_id`; `InvalidateUserTokens(user_id, purpose)` (sets used_at on unused).
  - `func httpx.RequireSameOrigin(appBaseURL string) func(http.Handler) http.Handler` — for non-GET/HEAD/OPTIONS: allow if `Origin` equals the app origin; else if no Origin, allow if `Referer` starts with app origin + `/`; else 403 `bad_origin`.

- [ ] **Step 1: Failing tests:** `TestConsumeAuthTokenSingleUse` (consume once → user id; second → `pgx.ErrNoRows`; expired → `ErrNoRows`); `TestGetUserByEmailCaseInsensitive`; origin tests: same Origin POST → passes; `Origin: https://evil.example` → 403 `bad_origin`; POST with no Origin and no Referer → 403; GET with evil Origin → passes.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Write queries, `sqlc generate` (install `github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0`; `make sqlc`), implement origin middleware.
- [ ] **Step 4:** Run → PASS.
- [ ] **Step 5: Commit** — `backend: sqlc user/token queries, same-origin guard`.

---

### Task 5: Sessions, client IP, rate limiting, auth middleware

**Files:**
- Create: `internal/session/store.go`, `internal/httpx/clientip.go`, `internal/httpx/ratelimit.go`, `internal/httpx/auth.go`
- Test: `internal/session/store_test.go`, `internal/httpx/clientip_test.go`, `internal/httpx/ratelimit_test.go`, `internal/httpx/auth_test.go`

**Interfaces:**
- Produces:
  - `session.Store` (`func session.NewStore(rdb *redis.Client, now func() time.Time) *Store`): `Create(ctx, userID int64) (token string, err error)`; `Lookup(ctx, token string) (userID int64, err error)` — `session.ErrNotFound` if missing; slides TTL to 30d when `last_seen` older than 1h; `Delete(ctx, token string) error`; `DeleteAllForUser(ctx, userID int64) error`. Keys per spec (`session:<hex sha256>`, set `user_sessions:<id>`).
  - `func httpx.ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr` — socket IP unless it's in `trusted`, then walk `X-Forwarded-For` right-to-left skipping trusted addresses, return first untrusted.
  - `httpx.RateLimiter` (`NewRateLimiter(rdb, now)`): `Allow(ctx, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error)` — fixed window via `INCR` + `EXPIRE NX`; key prefix `rl:`.
  - `func httpx.SetSessionCookie(w, token string, secure bool)`, `ClearSessionCookie(w, secure bool)`.
  - `type httpx.UserLoader func(ctx, id int64) (CurrentUser, error)`; `httpx.CurrentUser{ID int64; Role, Status string; EmailVerified bool}`; `func httpx.LoadSession(store *session.Store, load UserLoader) middleware` — sets user in context if cookie valid **and** status `active`, otherwise proceeds anonymous; `func httpx.RequireUser(next)` → 401 `unauthenticated`; `RequireVerified` → 403 `email_not_verified`; `RequireAdmin` → 403 `forbidden`; `func httpx.UserFrom(ctx) (CurrentUser, bool)`.

- [ ] **Step 1: Failing tests:**
  - store: create→lookup returns id; delete→`ErrNotFound`; `DeleteAllForUser` kills two sessions; with fake clock advanced 2h, lookup refreshes TTL (`TTL` ≈ 30d); stored Redis key never contains the raw token.
  - clientip: untrusted socket `9.9.9.9` + XFF `1.2.3.4` → `9.9.9.9`; trusted socket `127.0.0.1` + XFF `1.2.3.4, 127.0.0.1` → `1.2.3.4`.
  - ratelimit: limit 3 → 3 allowed, 4th denied with `retryAfter > 0`; advance the fake clock past the window → allowed again (keys are per window: `rl:<key>:<windowStartUnix>`, so the test does not depend on Redis expiry).
  - auth: valid session for suspended user → `RequireUser` returns 401 `unauthenticated` (Review Focus 3); unverified user hitting `RequireVerified` → 403 `email_not_verified`.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run → PASS.
- [ ] **Step 5: Commit** — `backend: redis sessions, client IP, rate limiting, auth middleware`.

---

### Task 6: Mailer

**Files:**
- Create: `internal/mail/mailer.go`, `smtp.go`, `memory.go`, `templates/verify_email.html`, `reset_password.html`, `password_changed.html`, `signup_attempt.html`
- Test: `internal/mail/mail_test.go`

**Interfaces:**
- Produces: `type mail.Message{To, Subject, HTML, Text string}`; `type mail.Mailer interface{ Send(ctx, Message) error }`; `func mail.NewSMTP(cfg config.SMTPConfig, from string) Mailer` (net/smtp; STARTTLS when available, auth only if username set); `type mail.Memory` with `Sent() []Message` and `Last(to string) (Message, bool)` for tests; `func mail.Render(name string, data any) (subject, html, text string, err error)` with templates embedded; data keys: `FirstName`, `Link`, `AppURL`.
- Links: verify `{APP_BASE_URL}/verify-email?token=…`; reset `{APP_BASE_URL}/reset-password?token=…`; signup_attempt links `/login` and `/forgot-password`.

- [ ] **Step 1: Failing tests:** `TestRenderVerify` (HTML contains the link and first name, HTML-escaped: name `<b>` renders as `&lt;b&gt;`); `TestSMTPAgainstMailpit` (skipped unless `SMTP_TEST_HOST` set; sends, then GET `http://localhost:8025/api/v1/messages` shows subject).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → PASS.
- [ ] **Step 5: Commit** — `backend: mailer with embedded templates`.

---

### Task 7: Email/password auth endpoints

**Files:**
- Create: `internal/auth/service.go`, `internal/auth/tokens.go`, `internal/auth/handlers.go`
- Modify: `internal/server/server.go` (mount routes, `LoadSession` globally, `RequireSameOrigin` on `/api/v1`)
- Test: `internal/auth/auth_test.go` (HTTP-level via `httptest.NewServer(server.New(deps))` with `mail.Memory`, cookie jar, `Origin` header set to `APP_BASE_URL`)

**Interfaces:**
- Consumes: Tasks 3–6.
- Produces:
  - `auth.Service` (`NewService(q *sqlc.Queries, pool, sessions *session.Store, mailer mail.Mailer, cfg config.Config, now func() time.Time)`): `Signup`, `Login`, `VerifyEmail`, `ResendVerification`, `ForgotPassword`, `ResetPassword` and `IssueToken(ctx, userID int64, purpose string) (raw string, err error)` (32 random bytes base64url; stores SHA-256; invalidates prior unused tokens of same purpose) — reused by Task 8.
  - Routes: `POST /api/v1/auth/signup|login|logout|verify-email|resend-verification|forgot-password|reset-password`, `GET /api/v1/auth/providers`. `logout` and `resend-verification` use `RequireUser`; resend on an already-verified user → 200 no-op.
  - Response for login/verify-email: 200 with the `/me` user JSON (shape defined in Task 9 as `users.MeResponse`; define it here in `internal/users/dto.go` and let Task 9 extend).
- Behaviors pinned by spec: signup always 202 `{"status":"check_email"}`; existing email → `signup_attempt` mail, no row; validation errors 400 `validation_failed` with `fields` (`email`, `password`, `first_name`, `last_name`); login wrong password **or** unknown email → 401 `invalid_credentials` (unknown email compares against a package-level dummy bcrypt hash); suspended → 403 `account_suspended`; Google-only user (no hash) logging in with a password → 401 `invalid_credentials`; forgot-password always 202; reset sets hash, consumes token, `DeleteAllForUser`, sends `password_changed`; invalid/used/expired token → 400 `invalid_token`.

- [ ] **Step 1: Failing tests** (one `t.Run` each):
  - `signup_new_then_verify_logs_in`: signup → 202, no cookie; `mail.Memory.Last` has verify link; POST verify-email with its token → 200 + `lunestay_session` cookie; `GET /me` 200 `email_verified: true`.
  - `signup_existing_email_same_response` (Review Focus 1): signup `"  Ann@Example.COM "`; signup `ANN@example.com` → identical 202 body; 1 row in users; second mail subject is the signup-attempt one.
  - `login_normalizes_email`: login `ann@example.com` succeeds after verifying the above.
  - `login_wrong_password_and_unknown_email_same_error`: both 401 `invalid_credentials`.
  - `verify_token_reuse_and_expiry` (Review Focus 2): second use → 400 `invalid_token`; token with clock advanced 25h → 400.
  - `reset_flow_revokes_sessions`: login in client A; forgot → reset with token in client B → 200; client A `GET /me` → 401; old password fails, new works; reset token reuse → 400 `invalid_token`; reset token after 61 min → 400.
  - `rate_limit_login`: 11th login attempt within window → 429 with `Retry-After`.
  - `password_rules`: 9 chars → 400 field `password`; 73-byte password → 400 `password_too_long`.
  - `suspended_cannot_login`: set status suspended in DB → 403 `account_suspended`.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement. Signup creation + token issue in one transaction; send mail after commit.
- [ ] **Step 4:** `go test -p 1 ./internal/auth/...` → PASS.
- [ ] **Step 5: Commit** — `backend: email/password auth (signup, verify, login, reset)`.

---

### Task 8: Google sign-in

**Files:**
- Create: `internal/auth/google.go`
- Modify: `internal/auth/handlers.go`, `internal/server/server.go`
- Test: `internal/auth/google_test.go`

**Interfaces:**
- Produces:
  - `type auth.GoogleIdentity{Sub, Email, GivenName, FamilyName, Picture string; EmailVerified bool}`
  - `type auth.GoogleProvider interface{ AuthURL(state, codeVerifier string) string; Exchange(ctx, code, codeVerifier string) (GoogleIdentity, error) }`; real impl `NewGoogleProvider(clientID, secret, redirectURL string)` using `x/oauth2` (S256 PKCE) + `go-oidc` ID token verification (checks `aud`, `iss`).
  - `func (s *Service) SignInWithGoogle(ctx, id GoogleIdentity) (userID int64, err error)` — matching rules exactly per spec "Google OAuth" (by sub → by verified email with the verified/unverified branches → create). Not-verified Google email → error code `google_email_unverified`.
  - Routes: `GET /api/v1/auth/google/start?next=/path` sets cookie `lunestay_oauth` (state, verifier, next; 10 min, HttpOnly, Lax) and 302s; `GET /api/v1/auth/google/callback` validates state, exchanges, sets session, 302 to `APP_BASE_URL + next` (only relative paths starting with `/` and not `//`; else `/`). Errors redirect to `/login?error=<code>`.
  - Redirect URL = `APP_BASE_URL + "/api/v1/auth/google/callback"`.
  - Callback is a GET — exempt from origin check by method already.

- [ ] **Step 1: Failing tests** (fake `GoogleProvider`):
  - `new_user_created_verified`: unknown sub+email → user created, `email_verified_at` set, `password_hash` NULL, `avatar_url` = picture.
  - `links_verified_local_account`: existing verified password user → linked, password still works.
  - `preaccount_takeover_blocked`: existing **unverified** password user with session in client A → Google sign-in links; `password_hash` NULL; client A `GET /me` → 401; old password login → 401.
  - `google_unverified_email_rejected`.
  - `callback_bad_state` → 302 to `/login?error=oauth_state`.
  - `next_param_open_redirect`: `next=//evil.com` → redirect to `APP_BASE_URL + "/"`.
  - `google_only_user_can_set_password_via_reset`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → PASS.
- [ ] **Step 5:** Document in `README.md` how to create the Google OAuth client: Web application; authorized JS origin `http://localhost:3000`; redirect URI `http://localhost:3000/api/v1/auth/google/callback` (prod: same path on the prod domain).
- [ ] **Step 6: Commit** — `backend: google sign-in with safe account linking`.

---

### Task 9: Profile, host, public profile, admin API + CLI

**Files:**
- Create: `internal/users/handlers.go`, `internal/users/dto.go` (extend), `internal/admin/service.go`, `internal/admin/handlers.go`, `cmd/admin/main.go`
- Modify: `internal/server/server.go`
- Test: `internal/users/users_test.go`, `internal/admin/admin_test.go`

**Interfaces:**
- Produces:
  - `users.MeResponse{ID int64; Email, FirstName, LastName string; Phone, Bio, AvatarURL *string; IsHost, EmailVerified, PhoneVerified bool; Role string; CreatedAt time.Time}` (json snake_case).
  - `users.PublicProfile{ID int64; FirstName string; AvatarURL, Bio *string; IsHost bool; JoinedAt time.Time}` — no last name, email, or phone.
  - Routes: `GET /api/v1/me`, `PATCH /api/v1/me` (partial; validation: names 1–100 chars, bio ≤ 1000, phone matches `^\+?[0-9 ]{7,20}$`; changing phone clears `phone_verified_at`), `POST /api/v1/me/become-host` (RequireVerified; idempotent 200), `GET /api/v1/users/{id}` (404 `not_found` for unknown **or suspended**), `GET /api/v1/admin/users?email=`, `POST /api/v1/admin/users/{id}/suspend|unsuspend` (RequireAdmin; suspend calls `DeleteAllForUser`).
  - `admin.Service`: `Promote(ctx, email)`, `Suspend(ctx, userID)`, `Unsuspend(ctx, userID)`, `FindByEmail(ctx, email)`.
  - CLI: `go run ./cmd/admin promote|suspend|unsuspend --email x@y` (reads `DATABASE_URL`, `REDIS_URL`).
- Add `make admin ARGS="promote --email x@y"`.

- [ ] **Step 1: Failing tests:** `TestPatchMeValidation` (empty first_name → 400 field `first_name`); `TestPatchMePhoneResetsVerification`; `TestBecomeHostRequiresVerified` (unverified → 403 `email_not_verified`; verified → 200, `is_host: true`); `TestPublicProfileHidesPrivateFields` (JSON has no `email`, `phone`, `last_name` keys); `TestAdminSuspendRevokesSessions` (admin suspends user B → B's `GET /me` 401; B's public profile 404; non-admin calling suspend → 403 `forbidden`); `TestAdminLookupByEmail`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run full suite `go test -p 1 ./...` → PASS.
- [ ] **Step 5: Commit** — `backend: profiles, become-host, admin suspend + CLI`.

---

### Task 10: Frontend foundation

**Files:**
- Modify: `apps/frontend/next.config.ts`, `src/app/layout.tsx`, `src/app/page.tsx`, `src/app/globals.css`, `package.json`
- Create: `src/lib/api.ts`, `src/lib/session.ts`, `src/proxy.ts`, `src/components/site-header.tsx`, `src/components/verify-banner.tsx`, `src/components/ui/*` (shadcn: button, input, label, form, card, dropdown-menu, avatar, alert, sonner), `components.json`
- Test: `src/lib/api.test.ts` (Vitest)

**Interfaces:**
- Produces:
  - `type User` (mirror of `MeResponse`, snake_case); `class ApiError extends Error {status: number; code: string; fields?: Record<string,string>}`.
  - `apiFetch<T>(path: string, init?: RequestInit): Promise<T>` — browser-side, relative `/api/v1${path}`, `credentials: "same-origin"`, throws `ApiError` from envelope (non-JSON → code `network_error`).
  - `serverFetch<T>(path, init?)` — server-only (`import "server-only"`), calls `${API_INTERNAL_URL}/api/v1${path}` forwarding the `lunestay_session` cookie and `Origin: APP_BASE_URL`; `cache: "no-store"`.
  - `getCurrentUser(): Promise<User | null>` (401 → null).
  - `next.config.ts` rewrites `/api/:path*` → `${API_INTERNAL_URL}/api/:path*`.
  - `proxy.ts` matcher `/account`: no `lunestay_session` cookie → redirect `/login?next=/account`.
  - Header: logo "Lunestay" → `/`; logged out: Log in / Sign up; logged in: avatar dropdown (Account, Log out → `POST /auth/logout`, `router.refresh()`).
  - Verify banner (rendered in layout when user exists and `!email_verified`): "Please verify your email." + Resend button (toast on success / rate-limited).
  - Metadata title "Lunestay"; neutral palette, one accent (`--primary`: rose `oklch(0.6 0.2 15)`).

- [ ] **Step 1:** Add Vitest; failing test `api.test.ts`: `apiFetch` on a mocked 400 envelope throws `ApiError` with `code === "validation_failed"` and `fields.email === "required"`; on mocked HTML 502 throws `code === "network_error"`.
- [ ] **Step 2:** `pnpm --filter frontend test` → FAIL. **Step 3:** Implement; `pnpm dlx shadcn@latest init` + add components. **Step 4:** Tests PASS; `pnpm --filter frontend check-types` and `lint` clean.
- [ ] **Step 5: Verify manually:** `make dev`; `curl -i localhost:3000/api/v1/auth/providers` → 200 JSON from Go (rewrite works); home page shows header.
- [ ] **Step 6: Commit** — `frontend: api client, session helper, header, verify banner`.

---

### Task 11: Frontend auth pages

**Files:**
- Create: `src/app/(auth)/layout.tsx` (centered card), `signup/page.tsx`, `login/page.tsx`, `verify-email/page.tsx`, `forgot-password/page.tsx`, `reset-password/page.tsx`, `src/lib/schemas.ts` (Zod)
- Test: `src/lib/schemas.test.ts`

**Interfaces:**
- Consumes: `apiFetch`, `ApiError`, `getCurrentUser`.
- Produces: Zod schemas `signupSchema`, `loginSchema`, `resetSchema` matching backend rules (password min 10, email trimmed+lowercased). Server `fields` errors map onto form fields via `form.setError`; non-field errors show in an `Alert`.
- Page behaviors:
  - signup → on 202, replace form with "Check your email — we sent a link to {email}."
  - login → on 200 `router.push(next ?? "/")` + `router.refresh()`; shows "Continue with Google" (link to `/api/v1/auth/google/start?next=…`) only when providers.google; shows `?error=` codes as friendly messages (`oauth_state`, `google_email_unverified`, `account_suspended`).
  - verify-email → client component auto-POSTs token once on mount (guard against React strict double-run with a ref); success → redirect `/` with toast; `invalid_token` → message + link to resend (if logged in) or login.
  - forgot-password → always shows "If an account exists, we sent a link."
  - reset-password → new password + confirm; success → `/login` with toast "Password updated. Please log in."
  - Logged-in users visiting signup/login are redirected to `/` (server check via `getCurrentUser`).

- [ ] **Step 1:** Failing schema tests: `signupSchema` rejects 9-char password, accepts and normalizes `"  A@B.com "` → `"a@b.com"`; `resetSchema` rejects mismatched confirm with error on `confirm`.
- [ ] **Step 2:** FAIL. **Step 3:** Implement pages. **Step 4:** Tests PASS; types + lint clean.
- [ ] **Step 5: Verify manually** in browser: full signup → Mailpit (http://localhost:8025) link → verified & logged in → logout → login → forgot → reset.
- [ ] **Step 6: Commit** — `frontend: signup, login, verify, forgot/reset pages`.

---

### Task 12: Account and public profile pages

**Files:**
- Create: `src/app/account/page.tsx`, `src/app/account/profile-form.tsx`, `src/app/users/[id]/page.tsx`
- Test: covered by Task 13 e2e + `schemas.test.ts` addition (`profileSchema`)

**Interfaces:**
- `/account` (server component, `getCurrentUser`, null → redirect login): profile form (first/last name, phone, bio) → `PATCH /me`, toast "Saved"; "Become a host" card (disabled with explanation when unverified; hidden when already host, replaced by "You're a host" badge); Log out button.
- `/users/[id]`: `serverFetch` public profile; 404 → `notFound()`; shows avatar (or initials), first name, "Host" badge, "Joined {Month YYYY}", bio.

- [ ] **Step 1:** Failing `profileSchema` test: bio of 1001 chars rejected; phone `abc` rejected.
- [ ] **Step 2:** FAIL. **Step 3:** Implement. **Step 4:** PASS; types + lint clean; manual check of both pages.
- [ ] **Step 5: Commit** — `frontend: account and public profile pages`.

---

### Task 13: Playwright smoke, CI, docs

**Files:**
- Create: `apps/frontend/playwright.config.ts`, `apps/frontend/e2e/auth.spec.ts`
- Rewrite: `.github/workflows/ci.yml`
- Modify: `README.md`, `DEVLOG.md`

**Interfaces:**
- e2e test `signup verify logout login` reads the verify link from Mailpit API (`GET http://localhost:8025/api/v1/search?query=to:<email>` then message HTML), uses a unique email per run, asserts header shows avatar after verify, shows "Log in" after logout, and avatar again after login.
- CI jobs:
  - `backend`: services `postgis/postgis:16-3.4` (port 5432, db `lunestay_test`), `redis:7-alpine`; Go 1.23; `go vet ./...`; `go test -p 1 -race ./...` with `TEST_DATABASE_URL`, `TEST_REDIS_URL`; sqlc diff check (`sqlc diff`).
  - `frontend`: pnpm 9, Node 22; `pnpm install --frozen-lockfile`; lint, check-types, test, build.
  - `e2e` (needs both): services postgis, redis, mailpit; migrate; start Go API and `next start` in background; `pnpm --filter frontend exec playwright test`.

- [ ] **Step 1:** Write `auth.spec.ts`; run locally with `make dev` running → PASS.
- [ ] **Step 2:** Add the `e2e` job to the existing CI; push; all three jobs green (`/tmp/claude-1000/-home-centrine-2025-projects-lunestay-lunestay/5aafbfc5-acca-41a3-99fc-b1db47e58894/scratchpad/ci-wait.sh $(git rev-parse HEAD)` (gh CLI is not installed; this polls the GitHub API)).
- [ ] **Step 3:** README: prerequisites (Docker with WSL integration, Go 1.23, Node 22, pnpm 9), quickstart (`cp .env.example .env && make up && make migrate && make dev`), Mailpit URL, Google OAuth setup (from Task 8), first admin (`make admin ARGS="promote --email …"`). DEVLOG: dated 2026-11-17 entry summarizing phase 1 and next phase (Listings).
- [ ] **Step 4: Commit** — `ci: backend, frontend and e2e pipelines; docs for phase 1`.
