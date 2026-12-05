# Lunestay (2025–2026)

A full-stack Airbnb-style marketplace for Kenya, built step by step to master
every layer of a real product. Guests search and book; hosts list places; money
moves in KES over M-Pesa and cards.

Stack: Next.js 16 • React 19 • Go 1.23 • PostgreSQL + PostGIS • Redis • MinIO •
Docker

**Phase 1 — foundation and accounts — is complete:** sign up, verify an email
address, log in (password or Google), reset a forgotten password, edit a
profile, become a host, and an admin CLI that can suspend an account.

## What you need

- Go 1.23
- Node 22 and pnpm 9
- PostgreSQL 16 with PostGIS, and Redis 7 — `docker compose up -d` brings up
  both, plus Mailpit for mail
- [goose](https://github.com/pressly/goose) is vendored as a library; the API
  binary runs migrations itself, so there is nothing extra to install

## Quickstart

```sh
docker compose up -d                   # Postgres, Redis, Mailpit
cp .env.example apps/backend/.env

cd apps/backend
go run ./cmd/api migrate               # apply every migration
go run ./cmd/api serve                 # API on :8080

cd ../..
pnpm install
pnpm --filter frontend dev             # app on http://localhost:3000
```

Open <http://localhost:3000>, create an account, then read the verification
mail in Mailpit at <http://localhost:8025> and click its link.

The browser only ever talks to `http://localhost:3000`. Next proxies `/api/*`
through to Go, so there is one origin and the session cookie stays
first-party — which is what lets the API refuse any cross-origin write.

**In production, route `/api/*` to the Go service at the edge instead**, on the
same hostname. The single origin is what matters, not which process answers,
and Next adds no `X-Forwarded-For`: proxying the API through it leaves the
service unable to tell one client from another, so every rate limit collapses
into one shared bucket. Set `TRUSTED_PROXIES` to the edge proxy's CIDR so the
header it writes is believed — and only then.

### Without Docker

If you cannot run Docker, the repo carries stand-ins for two of the three
services. You still need a PostgreSQL server you can reach.

```sh
cd apps/backend
go run ./cmd/devredis -addr 127.0.0.1:6379   # in-memory Redis
go run ./cmd/devmail                         # SMTP sink on :1025,
                                             # Mailpit's API on :8025
```

`cmd/devmail` serves the same three endpoints Mailpit does, so the inbox at
<http://localhost:8025> and the end-to-end tests work against either.

## Tests

```sh
cd apps/backend
TEST_DATABASE_URL=postgres://lunestay:lunestay@localhost:5432/lunestay_test?sslmode=disable \
  go test -p 1 -race ./...

cd ../..
pnpm --filter frontend test            # vitest
pnpm --filter frontend check-types
pnpm --filter frontend lint
```

Database tests skip themselves when `TEST_DATABASE_URL` is unset, so a bare
`go test ./...` still passes without a server. `TEST_REDIS_URL` is optional:
without it the tests use an in-process Redis.

### End to end

The Playwright suite drives a real browser against the running stack — Next,
Go, Postgres, Redis and a mail inbox, nothing stubbed.

```sh
pnpm --filter frontend build && pnpm --filter frontend start   # :3000
cd apps/frontend && pnpm exec playwright install chromium
pnpm exec playwright test
```

Signup is rate limited to 5 an hour per IP, so repeated local runs will
eventually be refused. Restart Redis to clear the counters.

## Listing photos

Photos are written through a small `Storage` interface, so where the bytes
live is configuration rather than code:

| Variable | Default | What it means |
|---|---|---|
| `STORAGE_BACKEND` | `filesystem` | `filesystem` or `s3`. |
| `STORAGE_PATH` | `./uploads` | Where `filesystem` writes. Git-ignored. |
| `S3_BUCKET` | — | Required when the backend is `s3`. |
| `S3_REGION` | — | Required when the backend is `s3`. |
| `S3_ENDPOINT` | — | Optional, for an S3-compatible service. |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | — | Required when the backend is `s3`. The AWS default credential chain is not consulted. |

The API serves every photo itself, from `/api/v1/photos/*`, whichever backend
holds it: a draft's photos are visible only to its host, and that decision
belongs in the service, not in a bucket policy.

A note on geography: a listing's pin is stored as two `DOUBLE PRECISION`
columns, not a PostGIS geometry. Phase 3 adds the geometry column and the
spatial index along with search, which is the first thing that needs them.

## The first admin

Roles are not self-service. Promote an account from the command line once it
exists:

```sh
cd apps/backend
go run ./cmd/admin promote --email you@example.com
go run ./cmd/admin suspend --email spammer@example.com
go run ./cmd/admin unsuspend --email spammer@example.com
```

A suspension takes effect on the suspended person's very next request: status
is re-read from the database on every call rather than trusted from the
session.

## Google sign-in

Google is optional. With no credentials configured the API's Google routes
return `404 google_disabled` and the frontend hides the button, so the rest of
the app works without it.

To turn it on, create an OAuth client in the
[Google Cloud console](https://console.cloud.google.com/apis/credentials):

1. **APIs & Services → Credentials → Create credentials → OAuth client ID**
2. Application type: **Web application**
3. **Authorised JavaScript origins:** `http://localhost:3000`
   (production: `https://<your-domain>`)
4. **Authorised redirect URIs:**
   `http://localhost:3000/api/v1/auth/google/callback`
   (production: `https://<your-domain>/api/v1/auth/google/callback`)
5. Put the client ID and secret in `.env` as `GOOGLE_CLIENT_ID` and
   `GOOGLE_CLIENT_SECRET`.

Both redirect URIs point at the **frontend** origin, not the Go service, for
the same single-origin reason as above.
