package listings

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// MaxBlockedDatesPerRequest bounds one calendar edit. A host dragging across a
// month selects tens of days, not thousands.
const MaxBlockedDatesPerRequest = 400

// ListAmenities returns the fixed amenity list, grouped by category.
func (s *Service) ListAmenities(ctx context.Context) ([]sqlc.Amenity, error) {
	all, err := s.q.ListAmenities(ctx)
	if err != nil {
		return nil, fmt.Errorf("list amenities: %w", err)
	}
	return all, nil
}

// AmenityIDs returns the amenities a listing has.
func (s *Service) AmenityIDs(ctx context.Context, listingID int64) ([]int64, error) {
	ids, err := s.q.ListAmenityIDsForListing(ctx, listingID)
	if err != nil {
		return nil, fmt.Errorf("list listing amenities: %w", err)
	}
	return ids, nil
}

// SetAmenities replaces a listing's amenities with exactly the ids given.
//
// Every id must be on the seeded list. Phase 3 filters search results on these,
// and an amenity that only one listing has is not something anyone can filter
// for - so an unknown id is a client bug, not a new amenity.
func (s *Service) SetAmenities(ctx context.Context, listingID, hostID int64, amenityIDs []int64) error {
	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return err
	}

	unique := make([]int64, 0, len(amenityIDs))
	seen := make(map[int64]bool, len(amenityIDs))
	for _, id := range amenityIDs {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}

	if len(unique) > 0 {
		known, err := s.q.CountAmenitiesByID(ctx, unique)
		if err != nil {
			return fmt.Errorf("check amenities: %w", err)
		}
		if int(known) != len(unique) {
			return httpx.Errorf(http.StatusBadRequest, "unknown_amenity",
				"One of those amenities isn't on the list.")
		}
	}

	// Replace in one transaction: a cleared-but-not-refilled listing would
	// silently lose everything the host had ticked.
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := q.ClearListingAmenities(ctx, listingID); err != nil {
			return fmt.Errorf("clear amenities: %w", err)
		}
		if len(unique) == 0 {
			return nil
		}
		if err := q.AddListingAmenities(ctx, sqlc.AddListingAmenitiesParams{
			ListingID: listingID, AmenityIds: unique,
		}); err != nil {
			return fmt.Errorf("add amenities: %w", err)
		}
		return nil
	})
}

// BlockedDates returns the dates a host has marked unavailable, between from
// and to inclusive.
func (s *Service) BlockedDates(ctx context.Context, listingID, hostID int64, from, to time.Time) ([]time.Time, error) {
	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return nil, err
	}
	if to.Before(from) {
		return nil, httpx.Errorf(http.StatusBadRequest, "bad_range",
			"The end of the range comes before its start.")
	}

	rows, err := s.q.ListBlockedDates(ctx, sqlc.ListBlockedDatesParams{
		ListingID: listingID,
		FromDate:  asDate(from),
		ToDate:    asDate(to),
	})
	if err != nil {
		return nil, fmt.Errorf("list blocked dates: %w", err)
	}

	out := make([]time.Time, 0, len(rows))
	for _, d := range rows {
		out = append(out, d.Time)
	}
	return out, nil
}

// SetBlockedDates blocks and unblocks dates in one go, which is what a host
// editing a month actually does.
func (s *Service) SetBlockedDates(ctx context.Context, listingID, hostID int64, block, unblock []time.Time) error {
	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return err
	}
	if len(block)+len(unblock) > MaxBlockedDatesPerRequest {
		return httpx.Errorf(http.StatusBadRequest, "too_many_dates",
			"That's more dates than one change can carry.")
	}

	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if len(unblock) > 0 {
			if err := q.UnblockDates(ctx, sqlc.UnblockDatesParams{
				ListingID: listingID, Dates: asDates(unblock),
			}); err != nil {
				return fmt.Errorf("unblock dates: %w", err)
			}
		}
		if len(block) > 0 {
			if err := q.BlockDates(ctx, sqlc.BlockDatesParams{
				ListingID: listingID, Dates: asDates(block),
			}); err != nil {
				return fmt.Errorf("block dates: %w", err)
			}
		}
		return nil
	})
}

// asDate drops the time of day. A calendar is about days, and a date that
// shifted by a timezone would be a booking bug phase 4 inherits.
func asDate(t time.Time) pgtype.Date {
	y, m, d := t.UTC().Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func asDates(ts []time.Time) []pgtype.Date {
	out := make([]pgtype.Date, 0, len(ts))
	for _, t := range ts {
		out = append(out, asDate(t))
	}
	return out
}
