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

## 2026-12-06 — Phase 2: listings

Summary:
- A host can take a place from nothing to published: six sections — basics,
  the space, location, photos, amenities, pricing — each saved as it is
  typed, with a calendar for blocking dates.
- A listing starts as a real row. "List a place" POSTs an empty draft before
  the host types anything, so closing the tab loses nothing and every later
  edit is a PATCH against a row that exists.
- Photos go through a `Storage` interface: a filesystem backend for
  development and CI, an S3 one for production. The API serves every photo
  itself from `/api/v1/photos/*`, because a draft's photos are visible only
  to its host and that is a decision for the service, not a bucket policy.
- Amenities are a seeded table, not free text. "WiFi", "wifi" and "Wi-Fi"
  cannot all be the same thing in a search filter, so phase 3 gets ids.
- The pin is dropped on an OpenStreetMap tile layer with no geocoder. A host
  knows where their house is, and every geocoding service wants either an API
  key or the address in a request to a third party.

What the design turns on:
- One status column — `draft`, `published`, `unpublished` — and no second
  `is_active` flag. Two flags would allow a published-but-inactive state
  nobody could explain.
- Every descriptive column is nullable, so an unanswered field is a different
  state from one answered with nothing. A table constraint,
  `published_listings_are_complete`, keeps an incomplete row from reaching
  `published` whatever writes it.
- The publish gate is one table in `requirements.go`, read by three things:
  the gate itself, the editor's per-section indicators, and the tests. A host
  told they are finished and then refused has been lied to by one of them, so
  there is only one of them.
- Money is `BIGINT` cents. Shillings in the box, cents on the wire; no float
  ever touches a price.
- A refused publish answers 422 with the fields still missing, and the editor
  renders each as a link to the section that answers it.

Deferred, on purpose:
- PostGIS. The pin is two `DOUBLE PRECISION` columns; the geometry column and
  its index arrive in phase 3 with search, which is the first thing to need
  them. The server this runs against has no PostGIS extension available.
- Reviews and messaging migrations, which referenced `bookings`. They move to
  phase 5, after phase 4 creates that table — migrating to head would
  otherwise fail outright.

Current state:
- Backend: `internal/listings` (service, patch, publish gate, photos,
  calendar), `internal/storage` (filesystem and S3), `RequireHost` in
  `internal/httpx`.
- Frontend: the host's places, a one-page editor with autosave, drag-ordered
  photos, the amenity grid, the map pin, the month calendar.
- Tests: Go HTTP tests against a real Postgres, vitest over the pure modules
  (money, autosave, photo rules, the month grid), and a Playwright journey
  that signs up, becomes a host and publishes a listing with nothing stubbed.

Next steps:
1. Phase 3 — search by place and dates, over PostGIS.
2. Phase 4 — booking and payment in KES, through Paystack.
3. Phase 5 — reviews and messaging.
