# Dev Log

## 2026-02-06
Summary:
- Built initial DB schema and migrations.
- Set up docker-compose services (Postgres/PostGIS, Redis, MinIO, OpenSearch).
- Backend has minimal /health endpoint.
- Frontend is still Next.js starter.

Current state:
- Backend: `apps/backend/main.go` (no go.mod yet)
- DB: migrations in `apps/backend/db/migrations/`
- Frontend: `apps/frontend/src/app/page.tsx` (starter)

Next steps:
1. Add Go module + DB connection.
2. Create listings CRUD endpoints.
3. Replace frontend starter with real home page.

Commands:
- `docker compose up -d`
- `./run-migrations.sh`
- `pnpm dev`

next:
1. Backend foundation
Create go.mod, add config/env handling, connect to Postgres, and add a minimal REST API (health + version + DB ping).

2. Listings API (first real feature)
Add DB access layer and CRUD endpoints for listings, run migrations, and seed data.

3. Frontend scaffold
Replace the Next.js starter with a real home page, listing cards, and basic layout tied to a stubbed API.

4. Full dev environment
Wire up Docker Compose + migrations + backend server + frontend dev server and document the workflow.
## 2026-12-05 — Phase 1: foundation and accounts

Summary:
- Accounts end to end: sign up, verify by email, log in, log out, forgotten
  password, edit a profile, become a host, view someone's public profile.
- Google sign-in, optional: with no credentials the routes 404 and the button
  hides. Linking Google to an existing email address is refused unless that
  address is already verified, so a Google account cannot take over a
  password account.
- Sessions live in Redis. The cookie holds an opaque 32-byte token; only its
  SHA-256 is stored, so a database dump does not hand over live sessions.
  30-day sliding window, refreshed at most hourly.
- An admin CLI (`cmd/admin`) promotes, suspends and unsuspends by email.
  Suspension bites on the next request: status is re-read from the database
  every time rather than trusted from the session.

What the design turns on:
- One origin. Next proxies `/api/*` to Go, so the cookie is first-party and
  the API can refuse any cross-origin write by comparing parsed Origin.
- No account enumeration. Signup and forgot-password always answer 202, and
  an unknown email is still compared against a dummy bcrypt hash so the
  timing does not give it away.
- Tokens are single-use and expiring (verify 24h, reset 1h), claimed and
  validated in one UPDATE so two clicks cannot both win.
- Rate limits are fixed-window Redis counters keyed by window start, which
  makes them testable with a fake clock: login 10/15min per IP+email, signup
  5/hour per IP, forgot and resend 3/hour per email.

Current state:
- Backend: `apps/backend` — chi, pgx + sqlc, goose migrations, go-redis.
  `cmd/api` (serve, migrate), `cmd/admin`, and two dev stand-ins,
  `cmd/devredis` and `cmd/devmail`, for machines without Docker.
- Frontend: `apps/frontend` — Next 16 App Router, Tailwind v4, hand-written
  Radix components, React Hook Form + Zod.
- Tests: Go unit and HTTP tests against a real Postgres, vitest on the
  frontend, and a Playwright suite that drives a browser through the whole
  signup-to-host flow with nothing stubbed.

One bug worth remembering: the Playwright test caught a header that lied. The
site header is server-rendered in the root layout from the session cookie, and
a client-side navigation inside that shared layout reuses the layout's
existing render — so after verifying an email the page greeted the person by
name while the header still offered "Log in". `router.refresh()` did not fix
it; it races the navigation that follows. Every auth transition now does a
full page load.

Next steps:
1. Phase 2 — listings: create, edit, photos, amenities, calendar.
2. Phase 3 — search by place and dates, over PostGIS.
3. Phase 4 — booking and payment in KES.
