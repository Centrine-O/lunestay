# Lunestay Phase 1 — Foundation & Accounts: Design

Date: 2026-11-17
Status: Approved

## Intent

Lunestay is an Airbnb-style marketplace for **Kenya**. Hosts list places;
guests search, book and pay in **KES** with **M-Pesa or cards**. The goal is
a system fit to take real money from real people, and good enough to show as a
portfolio piece.

The full build has six phases. Each one ships and works before the next starts:

1. **Foundation & accounts** (this document)
2. Listings: create and edit, photos (MinIO/S3), amenities, calendar
3. Search & browse: place and date search, map (PostGIS), listing pages
4. Booking & payments: availability, Paystack checkout (M-Pesa STK push +
   cards), funds held until about 24h after check-in, payouts to the host's
   M-Pesa or bank, cancellations and refunds
5. Trust: reviews, guest–host messaging, admin moderation
6. Launch: hosting, HTTPS, backups, monitoring, full CI/CD

Phase 1 turns the repo from a schema plus a starter page into a running
system. It gives you a Go API on a real foundation, people who can sign up and
log in, and a Next.js frontend wired to that API. Every later phase builds on
it.

## Decisions already made (with the user)

- Payments provider is **Paystack** (phase 4). Default currency is KES.
- Login is **email + password** and **"Continue with Google"**.
  - A verified phone number is **not** required at signup. It will be
    required at first booking (phase 4), because M-Pesa needs it anyway.
- Real-money standard: email verification, password reset, rate limiting,
  ownership checks, an admin role and suspension are in scope, not deferred.

## Technical decisions (Claude's call, stated to the user, not objected to)

- **Backend:** a single Go service, modular internally (no microservices).
  Go 1.23 (installed locally).
  - Router: `chi`. DB: `pgx/v5` + `sqlc` for type-safe queries.
  - Migrations: `goose`, replacing `run-migrations.sh`.
  - Logging: `log/slog` (JSON in prod, text in dev).
  - Config: environment variables, validated at startup. The service fails
    fast if a required variable is missing.
- **Sessions:** server-side, in Redis, keyed by an opaque random token
  (32 bytes, base64url). The browser holds it in a cookie (`HttpOnly`,
  `Secure` in prod, `SameSite=Lax`). No JWTs, so logout and suspension take
  effect immediately.
- **Passwords:** bcrypt, cost 12, as the schema doc already specifies.
  Minimum length 10. No composition rules.
- **Frontend:** Next.js 16 (App Router) + Tailwind v4 + shadcn/ui, already
  partly scaffolded in `apps/frontend`.
  - Switch it from npm (`package-lock.json`) to the pnpm workspace the
    monorepo uses.
- **Same-origin setup:** Next.js proxies `/api/*` to the Go service
  (rewrite), so the browser sees one origin. The cookie stays first-party and
  CORS isn't needed.
- **OpenSearch:** removed from docker-compose for now. PostGIS covers search
  until proven otherwise.
- **Testing:** Go integration tests run against a real Postgres and Redis
  (docker-compose locally, service containers in CI).
  - A Playwright smoke test covers the signup → verify → login flow.

## Approaches considered

**Architecture**
- **Modular monolith (chosen):** one deployable, one database, clear
  internal packages. This is the right size for a single developer and a
  launch-stage marketplace.
- **Microservices:** rejected. They add operational cost with no benefit at
  this scale.
- **Next.js full-stack, dropping Go:** rejected. Go is already the chosen
  backend and a learning goal of the project.

**Sessions**
- **Redis sessions (chosen):** revocation is immediate, which suspension
  needs.
- **JWT:** rejected. It can't be revoked without a denylist, which
  recreates sessions anyway.

**Login**
- **Email + password + Google (chosen by user).**
- **Phone + SMS OTP:** considered, since it's common in Kenya. Not chosen,
  because it adds SMS cost and another provider. Phone verification moves to
  first booking instead.

## Scope

### Repo and dev environment

- Add `apps/backend/go.mod` (module `github.com/<owner>/lunestay/backend`;
  the builder picks the owner path).
- Delete the untracked Go tarball in `apps/backend` (it's already in
  `.gitignore`).
- docker-compose:
  - keep postgres, redis and minio
  - remove opensearch
  - add **Mailpit** (local SMTP inbox at :8025) for dev email
- `.env.example` at the repo root documents every variable. `.env` is
  git-ignored (already the case).
- A `Makefile` (or `pnpm` scripts) gives one-command workflows: `up`,
  `migrate`, `dev`, `test`, `sqlc`.
- Update `DEVLOG.md` and `README.md` with the real workflow.

### Migrations

- Convert the existing `001`–`007` files to goose format. Each file gets a
  `-- +goose Up` section, a `-- +goose Down` section, and
  `StatementBegin/End` around the plpgsql function.
- This is safe because no environment outside local dev has run them.
  Anyone with a local DB from the old script drops the volume and re-runs.
- New migration **008_auth**:
  - `users.password_hash` becomes **nullable** (Google-only users have none).
  - Add `users.email_verified_at TIMESTAMPTZ NULL`.
  - Add `users.google_sub TEXT NULL UNIQUE`.
  - Add `users.phone_verified_at TIMESTAMPTZ NULL` (used in phase 4).
  - Add `users.role VARCHAR(20) NOT NULL DEFAULT 'user'`, with
    `CHECK (role IN ('user','admin'))`.
  - Add `users.status VARCHAR(20) NOT NULL DEFAULT 'active'`, with
    `CHECK (status IN ('active','suspended'))`.
  - Add a `CHECK (password_hash IS NOT NULL OR google_sub IS NOT NULL)`
    constraint.
  - Make the email unique case-insensitively: replace the plain unique and
    index with a unique index on `lower(email)`. Emails are stored
    lowercased.
  - Add table `auth_tokens`, for email verification and password reset
    tokens:

    | Column | Type | Notes |
    |--------|------|-------|
    | `id` | BIGSERIAL | |
    | `user_id` | BIGINT | FK → users, ON DELETE CASCADE |
    | `purpose` | VARCHAR(20) | `'verify_email'` or `'reset_password'` |
    | `token_hash` | BYTEA | UNIQUE; SHA-256 of the token sent by email (raw token never stored) |
    | `expires_at` | TIMESTAMPTZ | |
    | `used_at` | TIMESTAMPTZ | NULL until used |
    | `created_at` | TIMESTAMPTZ | |

- The booking overlap exclusion constraint is **not** part of phase 1. It's
  noted for phase 4, before any booking code is written.

### Backend layout (`apps/backend`)

```
cmd/api/main.go          wiring, graceful shutdown (SIGTERM, 15s drain)
internal/config          env parsing + validation
internal/httpx           JSON helpers, error envelope, middleware
                         (request ID, logging, recover, rate limit, auth)
internal/db              pgx pool, sqlc-generated code (db/queries/*.sql)
internal/auth            signup, login, logout, verify, reset, Google OAuth, sessions
internal/users           profile read/update, become-host
internal/mail            Mailer interface; SMTP impl (Mailpit dev, provider in prod)
db/migrations            goose files
db/queries               sqlc SQL
```

### API (all JSON, prefix `/api/v1`)

| Method & path | Auth | Purpose |
|---------------|------|---------|
| `GET /healthz` | – | Liveness (no prefix) |
| `GET /readyz` | – | DB + Redis ping (no prefix) |
| `POST /auth/signup` | – | email, password, first_name, last_name → always `202 {"status":"check_email"}`, no login (see Signup below) |
| `POST /auth/login` | – | email, password → session cookie |
| `POST /auth/logout` | session | Deletes session |
| `POST /auth/verify-email` | – | token → sets `email_verified_at` and logs the user in (session cookie) |
| `POST /auth/resend-verification` | session | Rate limited |
| `POST /auth/forgot-password` | – | email → always 202 (no account enumeration) |
| `POST /auth/reset-password` | – | token, new password → updates hash, **revokes all sessions** for that user |
| `GET /auth/google/start` | – | Redirect to Google (state + PKCE in a short-lived cookie) |
| `GET /auth/google/callback` | – | Exchange code, sign in or create user, redirect to frontend |
| `GET /me` | session | Current user |
| `PATCH /me` | session | first_name, last_name, bio, phone (phone stored unverified) |
| `POST /me/become-host` | session + verified email | Sets `is_host=true` |
| `GET /users/{id}` | – | Public profile: first name, avatar, bio, is_host, joined date. Never email or phone. |
| `GET /admin/users?email=` | admin | Look up a user by email (so suspend has an id) |
| `POST /admin/users/{id}/suspend` | admin | Sets status, revokes sessions |
| `POST /admin/users/{id}/unsuspend` | admin | |

Rules:

- **Error envelope:** `{"error":{"code":"...","message":"...","fields":{...}}}`.
  Codes are stable strings the frontend can switch on.
- **Unverified email:** can log in and browse. Cannot become a host, and in
  later phases cannot book.
- **Suspended user:** login returns `account_suspended`. Existing sessions
  are revoked at suspension time.
- **CSRF:** `SameSite=Lax`, plus an `Origin`/`Referer` check against the
  configured app origin on every non-GET request.
- **Rate limits** (Redis fixed window):
  - login: 10 per 15 min per IP+email
  - signup: 5 per hour per IP
  - forgot-password and resend-verification: 3 per hour per email
  - Over the limit returns 429 with `Retry-After`.
- **Login timing:** use the same work for an unknown email as for a wrong
  password (compare against a dummy bcrypt hash).

**Session handling**

- Redis key `session:<sha256(token)>` stores user_id, created_at and
  last_seen.
- 30-day sliding TTL, refreshed at most once per hour.
- A per-user set `user_sessions:<id>` enables revoking all of a user's
  sessions.
- Each request checks `users.status`, so suspension can't be bypassed
  through a cached session.

**Signup (no account enumeration)** — *Claude's call, from builder review*

- Signup always returns the same 202 "check your email" response.
  - **New email:** the user is created and a verification email is sent.
  - **Existing email:** nothing is created. A "someone tried to sign up with
    your address — log in or reset your password" email is sent instead.
- Signup does not log the user in. Clicking the verification link verifies
  the email **and** logs them in.
- An unverified user can still log in with their password later, as stated
  above.
- The e2e flow is: signup → open email in Mailpit → click verify → logged
  in → logout → login.

**Origins, cookies and client IP** — *Claude's call, from builder review*

- Everything the browser touches goes through the **frontend origin**,
  including the Google OAuth redirects.
- Dev Google redirect URI: `http://localhost:3000/api/v1/auth/google/callback`.
- Prod: one domain. Whatever sits in front, whether the Next rewrite or a
  reverse proxy, routes `/api/*` to Go.
- Next's rewrite passes 302s and `Set-Cookie` through unchanged.
- Cookies are host-only (no `Domain` attribute), `Path=/`.
- The only origin config is `APP_BASE_URL`.
- **Client IP for rate limits:** the client's real IP comes from
  `X-Forwarded-For`. It is trusted **only** when the request arrives from an
  address in `TRUSTED_PROXIES` (a CIDR list).
  - Dev sets this to the Next server.
  - Prod adds the edge proxy, decided in phase 6.
  - Otherwise the socket address is used.

**Google OAuth**

- Authorization code flow with PKCE. Scopes: `openid email profile`.
- Verify the ID token's `aud`, `iss` and `email_verified`.
- Account matching:
  - Match by `google_sub` first.
  - Otherwise, match by email, and only when Google says the email is
    verified:
    - **Local email already verified:** link the Google account.
    - **Local email unverified:** this blocks pre-account takeover, where
      someone else registered the address first with a password they know.
      Google proves ownership, so **clear `password_hash`, revoke all
      sessions**, link, and set `email_verified_at`.
  - Otherwise, create a new user.
  - Google-only users may use forgot-password to set a password. That
    proves email ownership too.

**Admin access:** the first admin is created by a CLI command
`go run ./cmd/admin promote --email ...`. There is no admin signup.

- Phase 1 has **no admin UI**. Admin actions are available through the API
  and the CLI (`promote`, `suspend`, `unsuspend` by email).
- The admin screens come in phase 5 with moderation. *(Claude's call.)*

**Email**

- Transactional emails: verify email, password reset, password changed
  notice.
- Plain HTML templates embedded with `embed`.
- Links point at `APP_BASE_URL`.
- Verification tokens expire in 24h; reset tokens in 1h. Both are
  single-use.

### Frontend (`apps/frontend`)

**Pages**

- `/` placeholder home with the site header (logo, login/signup or avatar
  menu)
- `/signup`
- `/login` (with Continue with Google)
- `/verify-email?token=` (auto-submits)
- `/forgot-password`, `/reset-password?token=`
- `/account` (edit profile, become host, logout)
- `/users/[id]` (public profile)

**Data and auth**

- Data fetching: server components call the Go API with the incoming cookie
  forwarded. Client forms post to `/api/v1/...` through the rewrite.
- Forms: React Hook Form + Zod. Field errors map from the error envelope's
  `fields`.
- Route protection: a Next.js proxy/middleware redirects unauthenticated
  users away from `/account` (checks cookie presence). The real check stays
  in the API.
- An "unverified email" banner shows on every page until the email is
  verified, with a resend button.

**Look**

- Clean and neutral for now (shadcn defaults, one accent color).
- The real brand direction gets decided with the user **before phase 3**,
  when browsing pages make the look matter.

### CI (`.github/workflows/ci.yml`)

Replace the placeholder with jobs that:

- run backend vet, tests (Postgres+PostGIS and Redis service containers), a
  goose up/down/up round-trip, and an sqlc diff check
- run frontend lint, typecheck and build
- run the Playwright smoke test against both apps (allowed to land as a
  follow-up in phase 1 if it slows things down, but must exist before
  phase 1 is called done)

## Goals

- `make up && make migrate && make dev` gives a working local stack from a
  fresh clone.
- A person can sign up, receive the verification email (Mailpit), verify,
  log out, log in, reset a forgotten password, sign in with Google, edit
  their profile and become a host.
- An admin can suspend a user, and that user is logged out everywhere
  immediately.
- CI is green and tests real behavior.

## Non-goals (this phase)

- Avatar upload. It needs storage, which comes in phase 2. The `avatar_url`
  field is shown if present; Google's picture URL fills it on Google signup.
- Phone verification by SMS (phase 4).
- Production deployment (phase 6). Phase 1 must not *block* deployment,
  though: config comes from env, there are no localhost assumptions in code,
  and secure cookies in prod.
- 2FA, account deletion UI, multiple OAuth providers.

## Anti-goals (would be a failure even if it "works")

- Storing raw tokens or passwords, or logging them.
- Account enumeration through signup, forgot-password or login responses or
  timings.
- A suspended user who stays logged in.
- Frontend-only auth checks that the API doesn't enforce.
- A migration system that can't tell what's been applied.

## Constraints

- Docker isn't currently reachable from WSL (`/var/run/docker.sock` is
  missing). The user needs Docker Desktop WSL integration, or Docker Engine
  in WSL, running before integration tests or the local stack can run.
- Production email provider: Resend or Postmark behind the `Mailer`
  interface, chosen at phase 6. Dev uses Mailpit.
- Google OAuth needs a Google Cloud OAuth client. The user creates it; the
  builder documents the exact redirect URIs (`<API>/api/v1/auth/google/callback`
  for dev and prod).

## Left to the builder

- Exact package boundaries inside `internal/`, and the test helper design.
- Email template copy.
- shadcn component choice and page layout details within "clean and
  neutral".
