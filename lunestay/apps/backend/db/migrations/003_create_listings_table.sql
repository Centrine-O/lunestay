-- +goose Up
-- Migration 003: the listings table.
--
-- Deliberately no PostGIS. A listing stores plain latitude and longitude; the
-- geometry column and its GIST index arrive in phase 3, alongside the search
-- that is the only thing needing them. Requiring the extension here would make
-- the whole of phase 2 untestable on a machine that cannot install it.
--
-- Almost every column is nullable, because a draft is a listing a host has
-- started and not finished. Completeness is enforced at publish time, by the
-- service (which names what is missing) and by the constraint at the foot of
-- this table (which is the floor under it).

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE listings (
    id                     BIGSERIAL PRIMARY KEY,
    host_id                BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    -- 'draft'       - being written, visible only to its host
    -- 'published'   - complete and live
    -- 'unpublished' - was live, taken down by its host, data intact
    status                 TEXT NOT NULL DEFAULT 'draft'
                           CHECK (status IN ('draft', 'published', 'unpublished')),

    title                  VARCHAR(150),
    description            TEXT,
    property_type          VARCHAR(50),
    room_type              VARCHAR(50),

    guest_capacity         SMALLINT CHECK (guest_capacity IS NULL OR guest_capacity > 0),
    bedrooms               SMALLINT CHECK (bedrooms IS NULL OR bedrooms >= 0),
    beds                   SMALLINT CHECK (beds IS NULL OR beds > 0),
    bathrooms              NUMERIC(3,1) CHECK (bathrooms IS NULL OR bathrooms > 0),

    -- Money is integer cents, never NUMERIC: Paystack charges in the currency's
    -- smallest unit, and integers cannot drift the way decimals-via-float can.
    price_per_night_cents    BIGINT CHECK (price_per_night_cents IS NULL OR price_per_night_cents > 0),
    cleaning_fee_cents       BIGINT CHECK (cleaning_fee_cents IS NULL OR cleaning_fee_cents >= 0),
    security_deposit_cents   BIGINT CHECK (security_deposit_cents IS NULL OR security_deposit_cents >= 0),
    currency                 CHAR(3) NOT NULL DEFAULT 'KES',

    location_lat           DOUBLE PRECISION CHECK (location_lat IS NULL OR location_lat BETWEEN -90 AND 90),
    location_lng           DOUBLE PRECISION CHECK (location_lng IS NULL OR location_lng BETWEEN -180 AND 180),
    location_address       TEXT,
    location_city          VARCHAR(100),
    location_country       VARCHAR(100) NOT NULL DEFAULT 'Kenya',

    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- The service refuses an incomplete publish and tells the host which
    -- fields are missing. This says the same thing to every other code path,
    -- now and in later phases. The photo requirement is not here: a table
    -- constraint cannot count rows in another table.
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
);

CREATE INDEX idx_listings_host_id ON listings(host_id);
CREATE INDEX idx_listings_status ON listings(status);
CREATE INDEX idx_listings_price ON listings(price_per_night_cents);

CREATE TRIGGER update_listings_updated_at
    BEFORE UPDATE ON listings
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- +goose Down
-- The uuid-ossp extension is deliberately left in place: other databases in
-- the cluster may rely on it, and dropping it is never what a rollback of this
-- migration means.
DROP TRIGGER IF EXISTS update_listings_updated_at ON listings;
DROP TABLE IF EXISTS listings;
