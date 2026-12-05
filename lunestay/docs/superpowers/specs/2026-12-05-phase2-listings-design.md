# Lunestay Phase 2 — Listings: Design

Date: 2026-12-05
Status: Draft — awaiting approval

## Intent

Phase 1 gave Lunestay people: signup, login, Google sign-in, email
verification, password reset, profiles, an admin role, and a `is_host` flag
nobody can do anything with yet. Phase 2 gives that flag a purpose.

A host creates a listing, describes the place, puts photos on it, ticks the
amenities it has, prices it in KES, blocks the dates it isn't available, and
publishes it. That is the whole of Phase 2.

**Why now:** nothing else in the roadmap can start without it. Phase 3 searches
listings, Phase 4 books them, Phase 5 reviews them. This is the first phase
that produces the thing the marketplace is actually a marketplace *for*.

**Who it serves:** a Kenyan host, often on a mid-range Android phone, on a
connection that drops. The design follows from that more than from anything
else: work is never lost, and nothing requires a desktop.

## Goals

- A host can take a place from nothing to published without losing work if
  they stop halfway, lose signal, or close the tab.
- A host can see, at a glance, what is still missing before they can publish.
- A host can edit anything about a published listing, and can take it down.
- Photos upload from a phone and survive the host reordering them.
- The data model Phase 3 searches and Phase 4 books is in place and correct.

## Non-goals

These are deliberately *not* in Phase 2, though they touch the same tables:

- **Public browsing or search.** No guest-facing listing page, no catalogue,
  no map search. That is Phase 3.
- **A rendered listing page, even a private one.** "Preview" in Phase 2 means
  the editor showing a host what they have entered — not a gallery-and-map
  listing page visible only to its owner. Building that page before any guest
  flow exists would be designing it blind, and Phase 3 is where its real
  requirements appear.
- **Bookings.** No `bookings` table, no availability checks against
  reservations, no pricing calculation beyond the per-night figure the host
  types. Phase 4.
- **Geo queries.** No PostGIS, no distance search, no map of many listings.
  See "Deferred: PostGIS" below.
- **Image processing.** No server-side resizing, thumbnails, or format
  conversion. Photos are stored as uploaded. Revisit when real photo sizes
  make it necessary.
- **Instant book, minimum/maximum nights, seasonal pricing.** Calendar rules
  beyond "this date is blocked" belong with booking logic in Phase 4.

## Anti-goals

Ways this phase could technically work and still be a failure:

- **A host loses a half-finished listing.** The single most likely reason a
  real host gives up. Any design where progress lives only in browser state
  has failed, however good it looks.
- **Publish succeeds with a listing that is not usable** — no photo, no price,
  no location. Phase 3 would then show guests something broken.
- **A host can read or edit another host's listing.** Phase 1 established
  ownership checks; Phase 2 is the first phase with resources to own.
- **The phase cannot be tested locally.** Phase 1 was verified entirely on
  this machine because CI is billing-locked. A Phase 2 that needs
  infrastructure the machine cannot run would be built blind.

## Constraints

- **No Docker, no system installs.** The developer's standing constraint.
  Everything must run from user-space binaries, Go modules, and pnpm packages.
  This rules out MinIO and a packaged PostGIS.
- **PostGIS is not available.** Verified: the local Postgres on `127.0.0.1:5433`
  offers `uuid-ossp` and not `postgis`.
- **CI has never run.** GitHub Actions is locked on the account for billing.
  The workflow is committed and correct as written, but every claim about
  Phase 2 passing will come from local runs until that lifts.
- **Stack is fixed by Phase 1**: Go 1.23 + chi + pgx/v5 + sqlc + goose on the
  back, Next.js 16 App Router + Tailwind v4 + hand-written Radix components +
  React Hook Form + Zod on the front, server-side Redis sessions throughout.
- **Migrations 003–008 exist but have never been applied anywhere.** No local
  database has them and nothing is deployed, so they can still be edited in
  place. This stops being true the moment Lunestay ships.

## Approaches

Three ways to get a listing out of a host and into the database were
considered. All three were shown as mockups; the host-facing shape was the
user's choice, the storage and geometry decisions were recommendations the
user accepted.

### Considered: a twelve-screen wizard, one question per screen

Airbnb's current flow. Each screen asks one thing in large type with a
progress bar. Best-in-class on a phone and genuinely pleasant.

**Rejected** because it is twelve routes and a pile of wizard state to build
in the phase that can least afford it, and it is tedious at desktop width
where a host doing serious editing actually sits.

### Considered: five grouped steps with Back and Next

Basics → Space → Location → Photos → Pricing, each a small form, saved per
step. The recommended option: it reads well at both widths and the step
boundaries are natural save points.

**Rejected by the user** in favour of the next one.

### Chosen: one page, section navigation, autosave

Everything on a single page at one URL. On desktop, a sticky sidebar lists the
six sections. On a phone, the sections collapse into accordion rows, each
showing its own state — "4 guests, 2 bd", "Photos: Needed" — so the page
doubles as the checklist of what is left to do. Publish stays reachable
throughout.

**Why it wins:** creating and editing become the same screen, which is less to
build than any wizard, not more. The mobile accordion answers the question a
draft listing actually raises — *what is still missing?* — which neither the
wizard nor a chip-row navigation does. One URL means a host returning to a
half-finished listing lands exactly where they left it.

**What it trades off:** a long page is easier to abandon than a wizard that
pulls you forward one question at a time. Completion state on every section
row is the mitigation, and it is the reason the accordion was chosen over a
sticky chip row.

## Decisions

### Draft state

`listings` gains a `status` column: `draft` or `published`. "Create listing"
writes an empty draft row immediately and redirects to its page, so a host's
work is on the server from the first keystroke, not in browser state.

Autosave is per section, debounced, through a PATCH that accepts a partial
listing. A draft accepts almost anything, including empty fields — a host
describing their place should never be stopped by a validation error on a
field they have not reached yet.

**The publish gate is separate from field validation.** Pressing Publish
checks: title, description, property type, room type, guest capacity, a
location, at least one photo, and a nightly price. A failed gate names each
missing item and links to its section. This is the only point where
completeness is enforced.

A **draft** can be deleted outright. A **published** listing can only be
unpublished, never hard-deleted, because Phase 4 will hang bookings off it and
Phase 5 reviews off those.

### Draft rows and NOT NULL

Migration 003 declares almost every listing column `NOT NULL`, with
`CHECK (… > 0)` on the numeric ones. An empty draft row cannot be inserted
into that table, so the draft decision above requires a third edit to 003:
**the descriptive columns become nullable and the CHECKs are relaxed to
permit NULL** (`price_per_night IS NULL OR price_per_night > 0`), so a zero
is still refused while an unanswered field is allowed.

Completeness is then enforced in two places rather than one. The service-layer
publish gate is the one a host interacts with, and it names what is missing.
Behind it, a table-level constraint holds that `status = 'published'` implies
the required columns are non-null — so no future code path, in this phase or
Phase 4, can publish a listing that Phase 3 would render broken. The anti-goal
is explicit that a bad publish is a failure; one of these alone is one bug
away from it.

The cost is that most `listings` fields arrive in Go as pointers. That is the
honest shape of the data: these fields genuinely may not have been answered.

### One visibility column, not two

Adding `status` beside the existing `is_active` would leave two overlapping
sources of truth for "can anyone see this", which is how Phase 3 ends up
showing unpublished listings in search results.

`is_active` and its index are **removed** from migration 003. `status` carries
all three states: `draft`, `published`, `unpublished`. Unpublishing moves a
listing to `unpublished` rather than back to `draft` — it has been complete
once, and re-publishing re-runs the gate but does not make the host retrace a
wizard. Phase 3 filters on `status = 'published'` and nothing else.

### Migrations 007 and 008 move to Phase 5

`007_create_reviews_tables.sql` has `booking_id ... REFERENCES bookings(id)`
in both review tables. With `bookings` deferred to Phase 4, migrating to head
would fail outright on a foreign key to a table that does not exist — and the
test database is supposed to migrate to head once the `TargetVersion` cap is
gone.

Reviews and messaging are Phase 5 work in the roadmap, so both migrations are
**removed now and recreated in Phase 5**, where they can be written against
the `bookings` table as Phase 4 actually leaves it. Phase 2's head is the
amenity seed, which takes the freed `007`.

*Cost if wrong:* the review and messaging schemas are rewritten rather than
reused. They have never been applied, so nothing is lost but the typing.

### Who may create a listing

A new `RequireHost` guard in `internal/httpx`, beside the existing
`RequireAdmin`: it requires `is_host` and a verified email, matching what
`POST /me/become-host` already demands. Creating a listing does not silently
make someone a host — Phase 1 built that as a deliberate step and it stays
deliberate. A non-host reaching `/host` gets an interstitial pointing at the
Become a host control on their account page.

### Serving photos

`listing_photos.url` stores a **relative API path**, never an absolute URL, so
rows stay valid across the filesystem and S3 backends and across host names.

`GET /api/v1/photos/{key}` serves the bytes and applies the same rule as the
listing itself: public once the listing is `published`, owner-only while it is
`draft` or `unpublished`. Draft privacy rests on the ownership check, not on
the object key being hard to guess.

### The six sections, and where the calendar lives

The six are **Basics, The space, Location, Photos, Amenities, Pricing**.

The calendar is **not** one of them. It is a sibling route — a listing with no
blocked dates is complete, so it has no completion state to show in the
accordion, and a month grid does not belong inside a form. It gets its own
page per listing, reachable from the editor and from the listings list.

### Pricing and currency

The Pricing section carries nightly price, cleaning fee, and security deposit.
All three become `BIGINT` cents; only the nightly price is required to
publish. Including the two optional ones now is cheap and saves teaching a
host a section that later grows fields.

`listings` gains `currency CHAR(3) NOT NULL DEFAULT 'KES'` — Phase 4 needs to
know what it is charging, and a column is cheaper now than a migration later.
`location_country` is written as `Kenya` by the server, not asked of the host.

### Deferred: PostGIS

Migration `003_create_listings_table.sql` is edited in place to remove
`CREATE EXTENSION postgis`, the `location_geom GEOMETRY(Point, 4326)` column,
and the two GIST indexes that depend on it. `location_lat` and `location_lng`
stay as the plain doubles they already are.

`internal/testutil.TargetVersion` loses its PostGIS probe and its hard cap at
migration version 2; the test database then migrates to the real head.

**Phase 3 owes a migration** that creates the extension, adds `location_geom`,
backfills it from the stored lat/lng, and builds the GIST index. Phase 3
cannot be started on this machine without PostGIS, which is the correct time
to need it — that is the phase whose whole purpose is geo search.

*Cost if wrong:* a backfill migration in Phase 3 over however many listings
exist. On a pre-launch database, nothing.

### Deferred: object storage

The spec named MinIO, which is Docker. Instead, photo storage goes behind a
`Storage` interface in the backend with two implementations:

- **Filesystem**, writing under a gitignored `uploads/` directory, serving
  through the API. Used in development and in every test.
- **S3-compatible**, for production — Cloudflare R2, DigitalOcean Spaces, or
  a real MinIO. Written in Phase 2 but not exercised until there is somewhere
  to deploy.

`listing_photos.key` already stores an object key, so the schema fits both
without change. Which implementation runs is an environment variable,
validated at startup like every other config value in Phase 1.

*Cost if wrong:* the S3 implementation is unverified against a real bucket
until Phase 6. The interface boundary is what keeps that cheap.

### Prices in KES

The money columns in migration 003 are `NUMERIC(10,2)`, which sqlc maps to
`pgtype.Numeric` — awkward in Go, and wrong for the payment processor. They
become **`BIGINT`, storing KES cents**.

Paystack charges in the currency's smallest unit, so Phase 4 wants cents
anyway, and integer cents cannot drift the way a float can. The UI shows and
accepts whole shillings; the conversion happens at the API boundary.

`bathrooms` stays `NUMERIC(3,1)` — half-bathrooms are real and it is not money
— with a sqlc override to `float64`.

*(This is the author's call, not the user's. Flagged here because it changes
a committed migration.)*

### Migration 006 is split

`006_create_calendar_tables.sql` currently creates both `blocked_dates` and
`bookings`, and defaults `bookings.currency` to `'USD'` in a KES marketplace.

Phase 2 takes `blocked_dates` only. `bookings` moves to its own migration in
Phase 4, where its currency default is corrected and its status values are
decided alongside the payment flow that drives them.

### Location entry

A draggable pin on an OpenStreetMap map (Leaflet, no API key, no account),
plus a typed street address and city. The host drops the pin; the stored
`location_lat`/`location_lng` are exactly what they dropped.

No geocoding service. Nominatim's usage policy asks for contact details in
the request, which is not something to send on a user's behalf, and the map
pin makes geocoding unnecessary: the host knows where their house is better
than a geocoder does.

### Photos

Up to 20 per listing. JPEG, PNG, or WebP, 10 MB each, enforced server-side —
the client-side check is a convenience, not the control. Drag to reorder;
`sort_order` is rewritten for the whole set on each reorder. The first photo
is the cover, which keeps the existing partial unique index on `is_cover`
honest without a separate control.

### Amenities

A fixed list, seeded by migration, grouped by category — essentials, kitchen,
bathroom, outdoor, safety. Hosts select with checkboxes and cannot add their
own: Phase 3 filters on amenities, and free-text amenities cannot be filtered.

### Calendar

A month grid for one listing. The host clicks or drags to block and unblock
dates, writing `blocked_dates`. Nothing else: no booking overlay, no pricing
rules, no minimum stay. Those arrive with Phase 4, which is where they have
meaning.

## Shape of the work

**Backend** — a new `internal/listings` package alongside `internal/auth` and
`internal/users`, following their established shape: `handlers.go`,
`service.go`, `dto.go`, tests beside them. A new `internal/storage` package
for the `Storage` interface and its two implementations. New sqlc query files
under `db/queries/`. Routes mounted in `internal/server`, behind the existing
session middleware, with an ownership check that is this phase's first real
use of the pattern.

**Frontend** — a listings area under `src/app/host/`, the one-page editor with
its six sections, and the components it needs that `components/ui` does not
yet have. Zod schemas in `src/lib/schemas.ts` beside the Phase 1 ones, shared
between the autosave PATCH and the publish gate.

**Testing** — as Phase 1: every test watched failing before the code exists,
Go tests against the real migrated Postgres, Vitest for frontend units, a
Playwright journey that takes a listing from empty draft to published.

## Left to the builder

- The exact HTTP shape of the autosave PATCH, and its debounce interval.
- Whether the six sections are six components or one driven by a schema.
- How the Leaflet map is loaded without hurting first paint.
- The seeded amenity list's exact contents.
- Error and empty states throughout, following Phase 1's existing voice.
