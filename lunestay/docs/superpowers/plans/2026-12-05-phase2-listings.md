# Phase 2 — Listings Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A verified host can take a place from an empty draft to a published listing — description, photos, amenities, KES pricing, location pin — and block the dates it is unavailable.

**Architecture:** A new `internal/listings` package in the Go service, following the shape of `internal/auth` and `internal/users` (handlers / service / dto / tests), plus a new `internal/storage` package putting photo bytes behind an interface with filesystem and S3 implementations. On the frontend, one page per listing at one URL — six sections, sidebar on desktop and accordion on mobile, autosaved through a partial PATCH — with the calendar as a sibling route.

**Tech Stack:** Go 1.23, chi v5, pgx v5, sqlc, goose v3 (all as Phase 1); `aws-sdk-go-v2` for the S3 backend; Next.js 16 App Router, React 19, Tailwind v4, React Hook Form + Zod, Leaflet + react-leaflet for the location pin, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-05-phase2-listings-design.md` — read it before starting any task.

## Global Constraints

- Everything in Phase 1's Global Constraints still holds: `/api/v1` prefix, the error envelope `{"error":{"code":…,"message":…,"fields":{…}}}`, the session cookie, same-origin enforcement on state-changing routes, never logging secrets.
- **No Docker, no system installs.** Postgres runs user-space on `127.0.0.1:5433` as role `lunestay`; `TEST_DATABASE_URL=postgres://lunestay@127.0.0.1:5433/lunestay_test?sslmode=disable`. Redis in tests is miniredis via `testutil.Redis(t)`.
- **PostGIS is not available and is not used.** No migration in this phase may `CREATE EXTENSION postgis` or declare a `GEOMETRY` column.
- **CI is billing-locked and has never run.** "Tests pass" means locally, in this session. Do not wait on a CI run.
- **Money is `BIGINT` KES cents** in the database and integer cents in JSON (`price_per_night_cents`, `cleaning_fee_cents`, `security_deposit_cents`). Shillings exist only in the UI.
- Listing status is exactly one of `draft`, `published`, `unpublished`. There is no `is_active` column.
- A listing another user owns is **404 `not_found`**, never 403 — existence is not leaked.
- Photo limits: at most 20 per listing, at most 10 MB each, content type sniffed server-side from the bytes and restricted to `image/jpeg`, `image/png`, `image/webp`.
- New env vars, added to `lunestay/.env.example`: `STORAGE_BACKEND` (`filesystem`|`s3`, default `filesystem`), `STORAGE_PATH` (default `./uploads`), `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`. Config fails fast when `STORAGE_BACKEND=s3` and any `S3_*` is empty.
- Commit messages use the trailer already in this repo's history.

## Review Focus

1. **Another host's listing.** `GET`/`PATCH`/`DELETE`/`POST .../publish` on a listing owned by someone else returns 404 `not_found` with no body detail, for every route in the phase. → tests in Task 5.
2. **Partial PATCH must not blank what it omits.** A PATCH carrying only `{"title":"x"}` leaves `description` and every other stored field untouched; a field explicitly `null` clears it. → tests in Task 4.
3. **Publishing an incomplete draft.** `POST /publish` on a draft missing a photo and a price returns 422 `incomplete` naming both fields, and the row stays `draft`; the table constraint refuses the same transition if the service check is bypassed. → tests in Task 6.
4. **A file that is not an image.** An upload whose bytes sniff as `text/html` is rejected 415 `unsupported_media_type` even when it is named `.jpg`; one over 10 MB is rejected 413 `file_too_large` without being written to storage. → tests in Task 8.
5. **Prices at the edges.** `price_per_night_cents` of `0` or negative is rejected 422; a value past `BIGINT` is rejected rather than wrapping; a draft may hold no price at all. → tests in Task 4.

---

## File Map

```
apps/backend/
  db/migrations/003_create_listings_table.sql   (modify)  no postgis; status; nullable; cents
  db/migrations/006_create_calendar_tables.sql  (modify)  blocked_dates only
  db/migrations/007_create_reviews_tables.sql   (delete)  → Phase 5
  db/migrations/008_create_messaging_tables.sql (delete)  → Phase 5
  db/migrations/007_seed_amenities.sql          (create)
  db/queries/listings.sql                       (create)
  db/queries/photos.sql                         (create)
  db/queries/amenities.sql                      (create)
  db/queries/blocked_dates.sql                  (create)
  internal/testutil/testutil.go                 (modify)  drop the PostGIS cap
  internal/httpx/auth.go                        (modify)  IsHost, RequireHost
  internal/auth/service.go                      (modify)  LoadCurrentUser fills IsHost
  internal/storage/storage.go                   (create)  Storage interface
  internal/storage/filesystem.go                (create)
  internal/storage/s3.go                        (create)
  internal/listings/service.go                  (create)
  internal/listings/photos.go                   (create)
  internal/listings/handlers.go                 (create)
  internal/listings/dto.go                      (create)
  internal/server/server.go                     (modify)  mount listings
  internal/config/config.go                     (modify)  storage settings
apps/frontend/src/
  lib/api.ts                                    (modify)  Listing, Photo, Amenity types
  lib/schemas.ts                                (modify)  listing schemas
  lib/money.ts                                  (create)  shillings ⇄ cents
  app/host/page.tsx                             (create)  the host's listings
  app/host/listings/[id]/page.tsx               (create)  the editor
  app/host/listings/[id]/editor.tsx             (create)
  app/host/listings/[id]/sections/*.tsx         (create)  six sections
  app/host/listings/[id]/calendar/page.tsx      (create)
  components/ui/{checkbox,textarea,accordion,select}.tsx  (create)
e2e/listing.spec.ts                             (create)
```

---

### Task 1: Schema

**Files:**
- Modify: `apps/backend/db/migrations/003_create_listings_table.sql`
- Modify: `apps/backend/db/migrations/006_create_calendar_tables.sql`
- Delete: `apps/backend/db/migrations/007_create_reviews_tables.sql`, `008_create_messaging_tables.sql`
- Create: `apps/backend/db/migrations/007_seed_amenities.sql`
- Modify: `apps/backend/internal/testutil/testutil.go`
- Test: `apps/backend/internal/db/migrate_test.go`

**Interfaces:**
- Produces: a `listings` table with `status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','unpublished'))`, `currency CHAR(3) NOT NULL DEFAULT 'KES'`, money columns `price_per_night_cents`/`cleaning_fee_cents`/`security_deposit_cents` as `BIGINT`, and every descriptive column nullable. `testutil.TargetVersion(t, url)` returns the real head for all callers.

- [ ] **Step 1: Write the failing tests** in `migrate_test.go`:
  - `TestMigrateToHeadWithoutPostGIS` — migrates to `dbx.LatestVersion()` against the test database and asserts no error, proving nothing in the chain needs the extension.
  - `TestDraftListingAcceptsEmptyColumns` — inserts `INSERT INTO listings (host_id) VALUES ($1)` and asserts it succeeds and the row's `status` is `draft`.
  - `TestPublishedListingMustBeComplete` — updates that row to `status='published'` and asserts the update fails with a constraint violation; fills title, description, property_type, room_type, guest_capacity, location_lat, location_lng, location_address, price_per_night_cents and asserts it then succeeds.
  - `TestAmenitiesAreSeeded` — asserts `SELECT count(*) FROM amenities` is greater than 10 and that every row has a non-empty `category`.

- [ ] **Step 2: Run them and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='postgres://lunestay@127.0.0.1:5433/lunestay_test?sslmode=disable' go test ./internal/db/ -run 'Migrate|Draft|Published|Amenities' -v`
Expected: FAIL — migration 003 still requires PostGIS.

- [ ] **Step 3: Rewrite migration 003**

Drop `CREATE EXTENSION postgis`, the `location_geom` column and both GIST indexes; keep `uuid-ossp`. Replace `is_active BOOLEAN` and `idx_listings_is_active` with the `status` column and an index on it. Make every column except `id`, `host_id`, `status`, `currency`, `created_at`, `updated_at` nullable, and relax each `CHECK` to `col IS NULL OR <original condition>`. Convert the three money columns to `BIGINT` cents. Add `currency`. Add the completeness constraint:

```sql
CONSTRAINT published_listings_are_complete CHECK (
    status <> 'published' OR (
        title IS NOT NULL AND description IS NOT NULL
        AND property_type IS NOT NULL AND room_type IS NOT NULL
        AND guest_capacity IS NOT NULL
        AND location_lat IS NOT NULL AND location_lng IS NOT NULL
        AND location_address IS NOT NULL
        AND price_per_night_cents IS NOT NULL
    )
)
```

Leave the photo requirement to the service: a table constraint cannot count rows in another table.

- [ ] **Step 4: Reduce migration 006 to `blocked_dates`**

Delete the `bookings` table, its indexes and its trigger from both Up and Down. Leave a comment naming Phase 4 as the owner of `bookings`.

- [ ] **Step 5: Delete 007 and 008; write the amenity seed as the new 007**

`007_seed_amenities.sql` inserts the fixed list with `ON CONFLICT (name) DO NOTHING`, categories `essentials`, `kitchen`, `bathroom`, `outdoor`, `safety`; at least 15 rows. Down deletes exactly the seeded names.

- [ ] **Step 6: Simplify `testutil`**

Delete `authMigrationVersion` and the `pg_available_extensions` probe. `TargetVersion` returns `dbx.LatestVersion()`.

- [ ] **Step 7: Run the whole backend suite**

Run: `cd apps/backend && TEST_DATABASE_URL='postgres://lunestay@127.0.0.1:5433/lunestay_test?sslmode=disable' go test -count=1 -p 1 ./...`
Expected: PASS, every package. Phase 1's tests now run against the full schema.

- [ ] **Step 8: Commit**

```bash
git add apps/backend/db/migrations apps/backend/internal/testutil apps/backend/internal/db
git commit -m "db: listings schema without PostGIS, drafts, KES cents"
```

---

### Task 2: The host guard

**Files:**
- Modify: `apps/backend/internal/httpx/auth.go`
- Modify: `apps/backend/internal/auth/service.go` (`LoadCurrentUser`)
- Test: `apps/backend/internal/httpx/auth_test.go`

**Interfaces:**
- Produces: `httpx.CurrentUser` gains `IsHost bool`; `func RequireHost(next http.Handler) http.Handler`.

- [ ] **Step 1: Write the failing tests** in `auth_test.go`:
  - `TestRequireHostRejectsAnonymous` — no cookie → 401 `unauthenticated`.
  - `TestRequireHostRejectsNonHost` — signed-in, verified, `is_host=false` → 403 `not_a_host` with message `You need to become a host first.`
  - `TestRequireHostRejectsUnverifiedHost` — `is_host=true`, email unverified → 403 `email_not_verified`.
  - `TestRequireHostAllowsVerifiedHost` — 200.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && go test ./internal/httpx/ -run RequireHost -v`
Expected: FAIL — `undefined: RequireHost`.

- [ ] **Step 3: Add `IsHost` to `CurrentUser` and implement `RequireHost`**

`RequireHost` checks, in order: authenticated, then `EmailVerified`, then `IsHost`. Verification is checked first so a host who has not verified gets the actionable message. Populate `IsHost` in `auth.Service.LoadCurrentUser` from the already-fetched user row.

- [ ] **Step 4: Run them and watch them pass**

Run: `cd apps/backend && go test ./internal/httpx/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/backend/internal/httpx apps/backend/internal/auth
git commit -m "httpx: a RequireHost guard"
```

---

### Task 3: Listing queries and the draft lifecycle

**Files:**
- Create: `apps/backend/db/queries/listings.sql`
- Create: `apps/backend/internal/listings/service.go`
- Test: `apps/backend/internal/listings/service_test.go`

**Interfaces:**
- Consumes: `sqlc.Queries`, `testutil.DB(t)`.
- Produces:
  ```go
  package listings

  var ErrNotFound = errors.New("listing not found")

  type Service struct{ /* q, pool, store, now */ }
  func NewService(q *sqlc.Queries, pool *pgxpool.Pool, store storage.Storage, now func() time.Time) *Service

  func (s *Service) CreateDraft(ctx context.Context, hostID int64) (sqlc.Listing, error)
  func (s *Service) Get(ctx context.Context, id, hostID int64) (sqlc.Listing, error)
  func (s *Service) ListForHost(ctx context.Context, hostID int64) ([]sqlc.Listing, error)
  func (s *Service) DeleteDraft(ctx context.Context, id, hostID int64) error
  ```
  Every method takes `hostID` and returns `ErrNotFound` when the row exists but belongs to someone else. `storage.Storage` arrives in Task 7; until then `NewService` accepts `nil` for it.

- [ ] **Step 1: Write the failing tests** in `service_test.go`:
  - `TestCreateDraftStartsEmpty` — the returned row has `Status == "draft"`, `HostID` as given, `Title == nil`.
  - `TestGetRefusesAnotherHost` — host B calling `Get` on host A's listing gets `ErrNotFound`.
  - `TestListForHostReturnsOnlyMine` — two hosts, two listings each; each sees two.
  - `TestDeleteDraftRemovesIt`, and `TestDeleteDraftRefusesPublished` — a published listing returns an error and stays.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -v`
Expected: FAIL — package does not compile.

- [ ] **Step 3: Write the sqlc queries**

`CreateListing :one` (host_id only), `GetListing :one` (by id), `ListListingsForHost :many` (ordered `updated_at DESC`), `DeleteListing :execrows` (`WHERE id = $1 AND host_id = $2 AND status = 'draft'`). Run `sqlc generate`.

- [ ] **Step 4: Implement the four service methods**

Ownership is a comparison in Go after `GetListing`, not a `WHERE host_id` clause, so the service can tell "absent" from "not yours" internally while returning the same error to the caller.

- [ ] **Step 5: Run them and watch them pass**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/backend/db/queries apps/backend/internal/db/sqlc apps/backend/internal/listings
git commit -m "listings: draft lifecycle"
```

---

### Task 4: Partial updates

**Files:**
- Modify: `apps/backend/db/queries/listings.sql`, `apps/backend/internal/listings/service.go`
- Test: `apps/backend/internal/listings/service_test.go`

**Interfaces:**
- Produces:
  ```go
  type PatchInput struct {
      Title              *string  `json:"title"`
      Description        *string  `json:"description"`
      PropertyType       *string  `json:"property_type"`
      RoomType           *string  `json:"room_type"`
      GuestCapacity      *int16   `json:"guest_capacity"`
      Bedrooms           *int16   `json:"bedrooms"`
      Beds               *int16   `json:"beds"`
      Bathrooms          *float64 `json:"bathrooms"`
      PricePerNightCents *int64   `json:"price_per_night_cents"`
      CleaningFeeCents   *int64   `json:"cleaning_fee_cents"`
      SecurityDepositCents *int64 `json:"security_deposit_cents"`
      LocationLat        *float64 `json:"location_lat"`
      LocationLng        *float64 `json:"location_lng"`
      LocationAddress    *string  `json:"location_address"`
      LocationCity       *string  `json:"location_city"`
  }
  func (s *Service) Patch(ctx context.Context, id, hostID int64, in PatchInput) (sqlc.Listing, error)
  ```
  A nil field is untouched. `location_country` is never in the input; the server writes `Kenya`.

- [ ] **Step 1: Write the failing tests:**
  - `TestPatchLeavesOmittedFieldsAlone` — set title and description, then PATCH title only; description is unchanged. **(Review Focus 2)**
  - `TestPatchRejectsZeroPrice` and `TestPatchRejectsNegativePrice` — 0 and −1 both return a validation error naming `price_per_night_cents`. **(Review Focus 5)**
  - `TestPatchAcceptsAbsentPrice` — a draft with no price patches fine. **(Review Focus 5)**
  - `TestPatchRejectsOversizedPrice` — `price_per_night_cents` above 100_000_000_00 returns a validation error rather than storing it. **(Review Focus 5)**
  - `TestPatchTrimsAndCapsText` — a 200-character title is rejected (the column is 150); surrounding whitespace is trimmed.
  - `TestPatchRefusesAnotherHost` — `ErrNotFound`.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -run Patch -v`
Expected: FAIL — `in.Patch undefined`.

- [ ] **Step 3: Write `UpdateListing :one`**

One statement using `COALESCE(sqlc.narg(col), col)` per column so an absent argument keeps the stored value, mirroring the pattern `UpdateProfile` already uses in `users.sql`.

- [ ] **Step 4: Implement `Patch` and its validation**

Validation returns `httpx.Errorf(422, "validation_failed", …)` carrying a `fields` map, as Phase 1's handlers do. Ranges: title ≤150 chars, description ≤5000, guest_capacity 1–50, bedrooms 0–50, beds 1–50, bathrooms 0.5–50, each money field 1–100_000_000_00 cents when present, latitude −90..90, longitude −180..180.

- [ ] **Step 5: Run them and watch them pass**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/backend/db/queries apps/backend/internal/db/sqlc apps/backend/internal/listings
git commit -m "listings: partial updates"
```

---

### Task 5: HTTP routes and ownership

**Files:**
- Create: `apps/backend/internal/listings/handlers.go`, `apps/backend/internal/listings/dto.go`
- Modify: `apps/backend/internal/server/server.go`
- Test: `apps/backend/internal/listings/handlers_test.go`

**Interfaces:**
- Produces:
  ```go
  func NewHandlers(s *Service) *Handlers
  func (h *Handlers) Routes(r chi.Router, requireHost func(http.Handler) http.Handler)
  func Detail(l sqlc.Listing, photos []sqlc.ListingPhoto, amenityIDs []int64) DetailResponse
  ```
  Routes mounted: `POST /listings`, `GET /listings`, `GET /listings/{id}`, `PATCH /listings/{id}`, `DELETE /listings/{id}`.

- [ ] **Step 1: Write the failing tests** using `testutil/apitest`, as Phase 1's handler tests do:
  - `TestCreateListingRequiresHost` — a signed-in non-host gets 403 `not_a_host`.
  - `TestCreateListingReturnsDraft` — 201 with `"status":"draft"` and an `id`.
  - `TestGetListingOfAnotherHostIs404` — and the body's code is `not_found`, with no hint the row exists. **(Review Focus 1)**
  - `TestPatchListingOfAnotherHostIs404`, `TestDeleteListingOfAnotherHostIs404`. **(Review Focus 1)**
  - `TestListListingsReturnsOnlyMine`.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -run Listing -v`
Expected: FAIL — no such routes (404 from the router's NotFound).

- [ ] **Step 3: Write `dto.go`**

`DetailResponse` carries the listing fields as JSON with the names in Task 4's `PatchInput`, plus `id`, `status`, `currency`, `created_at`, `updated_at`, `photos` (`[]PhotoResponse{ID, URL, SortOrder, IsCover}`) and `amenity_ids`. Null columns stay null in JSON — the editor needs to tell empty from unanswered.

- [ ] **Step 4: Write the handlers and mount them**

Map `ErrNotFound` → 404 `not_found`. In `server.go`, call `listingHandlers.Routes(r, httpx.RequireHost)` inside the existing `/api/v1` group so same-origin enforcement applies. `Detail` takes photos and amenity ids as arguments; until Tasks 8 and 9 exist, the handlers pass empty slices, and the DTO tests assert `[]` rather than `null` (the sqlc config already emits empty slices).

- [ ] **Step 5: Run the whole suite**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test -count=1 -p 1 ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/backend/internal/listings apps/backend/internal/server
git commit -m "listings: HTTP routes with ownership checks"
```

---

### Task 6: Publish and unpublish

**Files:**
- Modify: `apps/backend/db/queries/listings.sql`, `apps/backend/internal/listings/service.go`, `handlers.go`
- Test: `apps/backend/internal/listings/service_test.go`, `handlers_test.go`

**Interfaces:**
- Produces:
  ```go
  type IncompleteError struct{ Missing map[string]string }
  func (e *IncompleteError) Error() string

  func (s *Service) Publish(ctx context.Context, id, hostID int64) (sqlc.Listing, error)
  func (s *Service) Unpublish(ctx context.Context, id, hostID int64) (sqlc.Listing, error)
  ```
  Routes `POST /listings/{id}/publish`, `POST /listings/{id}/unpublish`.

- [ ] **Step 1: Write the failing tests:**
  - `TestPublishRefusesIncompleteDraft` — a draft missing a price and a photo returns `*IncompleteError` whose `Missing` has keys `price_per_night_cents` and `photos`, and the row is still `draft`. **(Review Focus 3)**
  - `TestPublishHTTPReturns422WithFields` — the handler answers 422, code `incomplete`, and `error.fields` names both. **(Review Focus 3)**
  - `TestDatabaseRefusesIncompletePublish` — a direct `UPDATE listings SET status='published'` on an incomplete row fails on the table constraint. **(Review Focus 3)**
  - `TestPublishSucceedsWhenComplete` — status becomes `published`.
  - `TestUnpublishKeepsTheData` — status becomes `unpublished`, every field intact; re-publishing succeeds and re-runs the gate.
  - `TestPublishedListingCannotBeDeleted` — `DeleteDraft` on it returns an error.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -run 'Publish|Unpublish|Database' -v`
Expected: FAIL — `undefined: IncompleteError`.

- [ ] **Step 3: Implement the gate**

`Publish` loads the listing and its photo count, builds `Missing` with a human message per absent requirement (title, description, property_type, room_type, guest_capacity, location, at least one photo, price), and returns `*IncompleteError` when it is non-empty. The required set is written once as a package-level table so the handler, the DTO's completion flags and the tests cannot drift apart.

- [ ] **Step 4: Run them and watch them pass**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/backend/db/queries apps/backend/internal/db/sqlc apps/backend/internal/listings
git commit -m "listings: the publish gate"
```

---

### Task 7: Storage

**Files:**
- Create: `apps/backend/internal/storage/storage.go`, `filesystem.go`, `s3.go`
- Modify: `apps/backend/internal/config/config.go`, `lunestay/.env.example`
- Test: `apps/backend/internal/storage/filesystem_test.go`

**Interfaces:**
- Produces:
  ```go
  package storage

  var ErrNotFound = errors.New("object not found")

  type Storage interface {
      Put(ctx context.Context, key, contentType string, r io.Reader) error
      Open(ctx context.Context, key string) (io.ReadCloser, string, error) // body, contentType
      Delete(ctx context.Context, key string) error
  }

  func NewFilesystem(root string) (*Filesystem, error)
  func NewS3(ctx context.Context, cfg S3Config) (*S3, error)
  type S3Config struct{ Endpoint, Region, Bucket, AccessKeyID, SecretAccessKey string }
  ```

- [ ] **Step 1: Write the failing tests** in `filesystem_test.go`, using `t.TempDir()`:
  - `TestFilesystemRoundTrip` — `Put` then `Open` returns the same bytes and the stored content type.
  - `TestFilesystemOpenMissingKey` — `ErrNotFound`.
  - `TestFilesystemRejectsEscapingKey` — a key of `../../etc/passwd` returns an error and writes nothing outside the root.
  - `TestFilesystemDeleteIsIdempotent` — deleting a missing key is not an error.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && go test ./internal/storage/ -v`
Expected: FAIL — package does not exist.

- [ ] **Step 3: Implement `Filesystem`**

Keys are validated against `^[A-Za-z0-9/_-]+\.[a-z]{3,4}$` and rejected if they contain `..`; the content type is stored in a sidecar `<key>.type` file so `Open` can return it without sniffing again.

- [ ] **Step 4: Implement `S3`**

`aws-sdk-go-v2` with a static credentials provider and a custom endpoint, so R2, Spaces and MinIO all work. It is not exercised by tests in this phase — say so in the file's doc comment.

- [ ] **Step 5: Wire config**

Add the env vars from Global Constraints to `config.Config`, validated at startup in the same style as Phase 1's existing checks.

- [ ] **Step 6: Run them and watch them pass**

Run: `cd apps/backend && go test ./internal/storage/ ./internal/config/ -v`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add apps/backend/internal/storage apps/backend/internal/config lunestay/.env.example
git commit -m "storage: an interface with filesystem and S3 backends"
```

---

### Task 8: Photos

**Files:**
- Create: `apps/backend/db/queries/photos.sql`, `apps/backend/internal/listings/photos.go`
- Modify: `apps/backend/internal/listings/handlers.go`, `internal/server/server.go`
- Test: `apps/backend/internal/listings/photos_test.go`

**Interfaces:**
- Produces:
  ```go
  func (s *Service) AddPhoto(ctx context.Context, listingID, hostID int64, filename string, size int64, r io.Reader) (sqlc.ListingPhoto, error)
  func (s *Service) ReorderPhotos(ctx context.Context, listingID, hostID int64, photoIDs []int64) error
  func (s *Service) DeletePhoto(ctx context.Context, listingID, hostID, photoID int64) error
  func (s *Service) OpenPhoto(ctx context.Context, key string, viewerID *int64) (io.ReadCloser, string, error)
  ```
  Routes: `POST /listings/{id}/photos` (multipart, field `file`), `PATCH /listings/{id}/photos/order` (`{"photo_ids":[…]}`), `DELETE /listings/{id}/photos/{photoID}`, and `GET /photos/*` mounted outside the host guard — a wildcard, not `{key}`, because keys contain slashes.

- [ ] **Step 1: Write the failing tests:**
  - `TestAddPhotoRejectsNonImage` — bytes beginning `<!DOCTYPE html>` named `evil.jpg` return 415 `unsupported_media_type`, and the storage backend holds nothing afterwards. **(Review Focus 4)**
  - `TestAddPhotoRejectsOversized` — 10 MB + 1 returns 413 `file_too_large` and writes nothing. **(Review Focus 4)**
  - `TestAddPhotoRejectsTwentyFirst` — the 21st upload returns 422 `too_many_photos`.
  - `TestFirstPhotoBecomesCover` — the first upload has `is_cover=true`, the second false.
  - `TestReorderRewritesSortOrderAndCover` — reordering makes the new first photo the cover and the old one not.
  - `TestReorderRejectsForeignPhotoID` — an id belonging to another listing returns an error and changes nothing.
  - `TestOpenPhotoOfDraftRefusesStranger` — a draft's photo returns `ErrNotFound` for a non-owner and the bytes for the owner.
  - `TestOpenPhotoOfPublishedIsPublic` — a published listing's photo opens with `viewerID == nil`.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -run Photo -v`
Expected: FAIL — `undefined: AddPhoto`.

- [ ] **Step 3: Write the queries and implement**

Keys are `listings/<listingID>/<random-16-hex>.<ext>`, with the extension taken from the sniffed type, not the filename. Sniff with `http.DetectContentType` over the first 512 bytes. Enforce the size limit with `io.LimitReader` so an oversized body is never buffered whole. `url` is stored as `/api/v1/photos/<key>` — relative, as the spec requires. Reorder rewrites `sort_order` for the whole set and sets `is_cover` on the first, in one transaction, so the partial unique index never sees two covers.

- [ ] **Step 4: Run them and watch them pass**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/backend/db/queries apps/backend/internal/db/sqlc apps/backend/internal/listings apps/backend/internal/server
git commit -m "listings: photo upload, ordering and serving"
```

---

### Task 9: Amenities and blocked dates

**Files:**
- Create: `apps/backend/db/queries/amenities.sql`, `blocked_dates.sql`
- Modify: `apps/backend/internal/listings/service.go`, `handlers.go`
- Test: `apps/backend/internal/listings/calendar_test.go`

**Interfaces:**
- Produces:
  ```go
  func (s *Service) ListAmenities(ctx context.Context) ([]sqlc.Amenity, error)
  func (s *Service) SetAmenities(ctx context.Context, listingID, hostID int64, amenityIDs []int64) error
  func (s *Service) BlockedDates(ctx context.Context, listingID, hostID int64, from, to time.Time) ([]time.Time, error)
  func (s *Service) SetBlockedDates(ctx context.Context, listingID, hostID int64, block, unblock []time.Time) error
  ```
  Routes: `GET /amenities` (behind `RequireUser`, not `RequireHost` — the editor loads it before anything is saved), `PUT /listings/{id}/amenities`, `GET /listings/{id}/blocked-dates?from=&to=`, `PUT /listings/{id}/blocked-dates`.

- [ ] **Step 1: Write the failing tests:**
  - `TestSetAmenitiesReplacesTheSet` — setting {1,2} then {2,3} leaves exactly {2,3}.
  - `TestSetAmenitiesRejectsUnknownID` — an id not in `amenities` returns a validation error and changes nothing.
  - `TestBlockDatesIsIdempotent` — blocking the same date twice leaves one row and no error.
  - `TestUnblockRemovesOnlyWhatIsNamed`.
  - `TestBlockedDatesRangeIsInclusive` — `from` and `to` are both returned when blocked.
  - `TestCalendarRefusesAnotherHost` — `ErrNotFound` on both methods.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test ./internal/listings/ -run 'Amenit|Block|Calendar' -v`
Expected: FAIL — undefined methods.

- [ ] **Step 3: Write the queries and implement**

`SetAmenities` deletes and re-inserts inside one transaction. `SetBlockedDates` uses `ON CONFLICT (listing_id, date) DO NOTHING` for blocks and a `date = ANY($2)` delete for unblocks. Dates are handled as `date` in UTC, never as timestamps — a booking calendar that shifts by a timezone is a bug Phase 4 would inherit.

- [ ] **Step 4: Run the whole suite**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test -count=1 -p 1 ./...`
Expected: PASS. The backend is now complete for this phase.

- [ ] **Step 5: Commit**

```bash
git add apps/backend
git commit -m "listings: amenities and blocked dates"
```

---

### Task 10: Frontend types, money and the listings page

**Files:**
- Modify: `apps/frontend/src/lib/api.ts`, `lib/schemas.ts`
- Create: `apps/frontend/src/lib/money.ts`, `lib/money.test.ts`
- Create: `apps/frontend/src/app/host/page.tsx`, `app/host/host-screen.tsx`
- Modify: `apps/frontend/src/proxy.ts` (matcher gains `/host/:path*`)

**Interfaces:**
- Produces: `Listing`, `ListingPhoto`, `Amenity` types mirroring `DetailResponse`; `shillingsToCents(value: string): number | null` and `centsToShillings(cents: number | null): string`; `listingPatchSchema` in `schemas.ts`.

- [ ] **Step 1: Write the failing tests** in `money.test.ts`:
  - `"1500"` → `150000`; `"1,500"` → `150000`; `"0"` → `null`; `""` → `null`; `"abc"` → `null`; `"12.5"` → `null` (KES is entered whole).
  - `centsToShillings(150000)` → `"1,500"`; `centsToShillings(null)` → `""`.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/frontend && pnpm vitest run src/lib/money.test.ts`
Expected: FAIL — module not found.

- [ ] **Step 3: Implement `money.ts` and add the types and schema**

- [ ] **Step 4: Build `/host`**

A server component listing the host's listings through `serverFetch`, each row showing its cover photo, title (or "Untitled listing"), status badge and a link to the editor; a "Create a listing" button that POSTs and navigates to the new draft; an empty state; and, for a signed-in non-host, the interstitial pointing at Become a host on the account page. Add `/host/:path*` to the proxy matcher so signed-out visitors are redirected to login, as `/account` already is.

- [ ] **Step 5: Run the checks**

Run: `cd apps/frontend && pnpm exec tsc --noEmit && pnpm exec eslint . && pnpm vitest run`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/frontend/src
git commit -m "frontend: the host's listings"
```

---

### Task 11: The editor shell

**Files:**
- Create: `apps/frontend/src/app/host/listings/[id]/page.tsx`, `editor.tsx`, `use-autosave.ts`
- Create: `apps/frontend/src/components/ui/textarea.tsx`, `checkbox.tsx`, `accordion.tsx`, `select.tsx`
- Create: `apps/frontend/src/app/host/listings/[id]/sections/{basics,space,pricing}.tsx`
- Test: `apps/frontend/src/app/host/listings/[id]/use-autosave.test.ts`

**Interfaces:**
- Produces: `useAutosave(listingId: number, onSaved: (l: Listing) => void)` returning `{ save(patch: Partial<Listing>): void; status: "idle" | "saving" | "saved" | "error" }`, debounced 800 ms, coalescing pending patches into one request.

- [ ] **Step 1: Write the failing tests** for `useAutosave` with fake timers:
  - `TestCoalescesRapidEdits` — three `save` calls inside the debounce window issue one PATCH carrying the merged fields.
  - `TestKeepsLatestValuePerField` — two edits to the same field send only the later one.
  - `TestSurfacesFailureAsErrorStatus` — a rejected PATCH leaves `status === "error"` and does not drop the edit.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/frontend && pnpm vitest run src/app/host/listings`
Expected: FAIL — module not found.

- [ ] **Step 3: Implement the hook, then the shell**

The shell renders the six sections as a sidebar at `md` and up and as an accordion below it, each with a completion indicator derived from the same required-field list the API uses. Basics, The space and Pricing are built here; Location, Photos and Amenities arrive in Task 12.

- [ ] **Step 4: Run the checks**

Run: `cd apps/frontend && pnpm exec tsc --noEmit && pnpm exec eslint . && pnpm vitest run`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/frontend/src
git commit -m "frontend: the listing editor shell with autosave"
```

---

### Task 12: Location, photos and amenities sections

**Files:**
- Create: `apps/frontend/src/app/host/listings/[id]/sections/{location,photos,amenities}.tsx`
- Create: `apps/frontend/src/app/host/listings/[id]/sections/map-pin.tsx`
- Modify: `apps/frontend/package.json` (add `leaflet`, `react-leaflet`, `@types/leaflet`)

- [ ] **Step 1: Write the failing test**

`sections/photos.test.tsx`: `TestRejectsOversizedFileBeforeUpload` — choosing an 11 MB file shows "That photo is larger than 10 MB." and issues no request. The server check in Task 8 is the control; this is the courtesy.

- [ ] **Step 2: Run and watch it fail**

Run: `cd apps/frontend && pnpm vitest run src/app/host/listings/[id]/sections`
Expected: FAIL — module not found.

- [ ] **Step 3: Build the three sections**

Location: a draggable Leaflet marker over OpenStreetMap tiles, centred on Nairobi for a new listing, plus address and city inputs; loaded with `next/dynamic` and `ssr: false`, because Leaflet touches `window` at import. Photos: a file input and a grid with drag-to-reorder, the first tile marked Cover. Amenities: checkboxes grouped by the categories the API returns.

- [ ] **Step 4: Run the checks**

Run: `cd apps/frontend && pnpm exec tsc --noEmit && pnpm exec eslint . && pnpm vitest run && pnpm build`
Expected: PASS, including the production build — the dynamic import is exactly what a build catches.

- [ ] **Step 5: Commit**

```bash
git add apps/frontend
git commit -m "frontend: location pin, photos and amenities"
```

---

### Task 13: Publishing and the calendar

**Files:**
- Modify: `apps/frontend/src/app/host/listings/[id]/editor.tsx`
- Create: `apps/frontend/src/app/host/listings/[id]/calendar/page.tsx`, `calendar-grid.tsx`
- Test: `apps/frontend/src/app/host/listings/[id]/calendar/calendar-grid.test.tsx`

- [ ] **Step 1: Write the failing tests** for `calendar-grid.tsx`:
  - `TestRendersTheMonthWithBlockedDatesMarked`.
  - `TestClickingTogglesADate` — clicking a free date calls `onChange` with it in `block`; clicking a blocked one puts it in `unblock`.
  - `TestPastDatesAreNotClickable`.

- [ ] **Step 2: Run and watch them fail**

Run: `cd apps/frontend && pnpm vitest run src/app/host/listings/[id]/calendar`
Expected: FAIL — module not found.

- [ ] **Step 3: Build the calendar page and the publish control**

The Publish button posts and, on 422 `incomplete`, renders the returned `fields` as a list that links to each section. Unpublish and Delete live beside it, Delete only for a draft and behind a confirmation naming the listing.

- [ ] **Step 4: Run the checks**

Run: `cd apps/frontend && pnpm exec tsc --noEmit && pnpm exec eslint . && pnpm vitest run && pnpm build`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/frontend/src
git commit -m "frontend: publishing and the availability calendar"
```

---

### Task 14: The journey, end to end

**Files:**
- Create: `apps/frontend/e2e/listing.spec.ts`
- Modify: `.github/workflows/ci.yml`, `lunestay/README.md`, `lunestay/DEVLOG.md`

- [ ] **Step 1: Write the failing test**

`listing.spec.ts`, one journey against the real stack: sign up → verify email → become a host → create a listing → fill every section → upload a photo from a fixture file → tick amenities → set a price → publish → see it listed as Published → block two dates on the calendar → reload and see them still blocked.

- [ ] **Step 2: Run and watch it fail**

Run: `cd apps/frontend && pnpm exec playwright test e2e/listing.spec.ts`
Expected: FAIL at the first step the UI does not yet satisfy.

- [ ] **Step 3: Fix what the journey exposes**

Anything that fails here is a real defect in Tasks 10–13, not a reason to weaken the test. Scope locators to roles and regions, as Phase 1's spec does, so the assertions stay honest.

- [ ] **Step 4: Update CI and the docs**

The `backend` job gains `STORAGE_BACKEND=filesystem` and `STORAGE_PATH`, and drops nothing. README gains the storage env vars and a line on PostGIS arriving in Phase 3. DEVLOG gains a dated Phase 2 entry in the voice of the Phase 1 one.

- [ ] **Step 5: Run everything**

Run: `cd apps/backend && TEST_DATABASE_URL='…' go test -count=1 -p 1 ./... && cd ../frontend && pnpm exec tsc --noEmit && pnpm exec eslint . && pnpm vitest run && pnpm build && pnpm exec playwright test`
Expected: PASS throughout.

- [ ] **Step 6: Commit**

```bash
git add .
git commit -m "e2e: a listing from draft to published"
```
