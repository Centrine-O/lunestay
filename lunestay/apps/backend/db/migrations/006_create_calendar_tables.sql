-- +goose Up
-- Migration 006: blocked_dates.
--
-- Dates a host has marked unavailable. That is the whole of phase 2's
-- calendar: no reservations, no minimum stay, no seasonal pricing.
--
-- The `bookings` table belongs to phase 4 and is created there, with the
-- payment flow that gives its status values meaning and its currency a
-- correct default. It is deliberately not here: a bookings table written
-- before the booking flow would be guessed at, not designed.

CREATE TABLE blocked_dates (
    id         BIGSERIAL PRIMARY KEY,
    listing_id BIGINT NOT NULL REFERENCES listings(id) ON DELETE CASCADE,
    date       DATE NOT NULL,
    reason     TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (listing_id, date)
);

CREATE INDEX idx_blocked_dates_listing_id_date ON blocked_dates(listing_id, date);

-- +goose Down
DROP TABLE IF EXISTS blocked_dates;
