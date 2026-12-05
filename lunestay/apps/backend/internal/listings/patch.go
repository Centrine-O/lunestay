package listings

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// Field limits. The text ones match the column widths in migration 003; the
// rest are the range a real place falls in, so a typo is caught here rather
// than becoming a listing for ninety bedrooms.
const (
	MaxTitleLength       = 150
	MaxDescriptionLength = 5000
	MaxAddressLength     = 500
	MaxCityLength        = 100
	MaxTypeLength        = 50

	// MaxMoneyCents is KES 100,000,000 a night - far above any real listing,
	// and well inside what a BIGINT and phase 4's arithmetic can hold.
	MaxMoneyCents int64 = 100_000_000_00
)

// PatchInput is a partial listing. Every field is a pointer because autosave
// sends one section at a time: nil means "this patch did not mention it", not
// "clear it".
type PatchInput struct {
	Title                *string  `json:"title"`
	Description          *string  `json:"description"`
	PropertyType         *string  `json:"property_type"`
	RoomType             *string  `json:"room_type"`
	GuestCapacity        *int16   `json:"guest_capacity"`
	Bedrooms             *int16   `json:"bedrooms"`
	Beds                 *int16   `json:"beds"`
	Bathrooms            *float64 `json:"bathrooms"`
	PricePerNightCents   *int64   `json:"price_per_night_cents"`
	CleaningFeeCents     *int64   `json:"cleaning_fee_cents"`
	SecurityDepositCents *int64   `json:"security_deposit_cents"`
	LocationLat          *float64 `json:"location_lat"`
	LocationLng          *float64 `json:"location_lng"`
	LocationAddress      *string  `json:"location_address"`
	LocationCity         *string  `json:"location_city"`
}

// propertyTypes and roomTypes are the vocabularies phase 3 will filter on.
// Free text here would be unfilterable later.
var propertyTypes = map[string]bool{
	"house": true, "apartment": true, "cottage": true, "villa": true,
	"guesthouse": true, "bungalow": true, "studio": true, "room": true,
}

var roomTypes = map[string]bool{
	"entire_place": true, "private_room": true, "shared_room": true,
}

// Patch applies a partial update to a listing its host owns.
//
// Validation runs over the whole input before anything is written, so a host
// who got two fields wrong hears about both at once rather than one per
// round trip.
func (s *Service) Patch(ctx context.Context, id, hostID int64, in PatchInput) (sqlc.Listing, error) {
	if _, err := s.Get(ctx, id, hostID); err != nil {
		return sqlc.Listing{}, err
	}

	clean, fields := validate(in)
	if len(fields) > 0 {
		return sqlc.Listing{}, httpx.ValidationError(fields)
	}

	var updated sqlc.Listing
	err := s.inTx(ctx, func(q *sqlc.Queries) error {
		var err error
		updated, err = q.UpdateListing(ctx, sqlc.UpdateListingParams{
			ID:                   id,
			HostID:               hostID,
			Title:                clean.Title,
			Description:          clean.Description,
			PropertyType:         clean.PropertyType,
			RoomType:             clean.RoomType,
			GuestCapacity:        clean.GuestCapacity,
			Bedrooms:             clean.Bedrooms,
			Beds:                 clean.Beds,
			Bathrooms:            clean.Bathrooms,
			PricePerNightCents:   clean.PricePerNightCents,
			CleaningFeeCents:     clean.CleaningFeeCents,
			SecurityDepositCents: clean.SecurityDepositCents,
			LocationLat:          clean.LocationLat,
			LocationLng:          clean.LocationLng,
			LocationAddress:      clean.LocationAddress,
			LocationCity:         clean.LocationCity,
		})
		if err != nil {
			return fmt.Errorf("update listing: %w", err)
		}

		// An edit that would make a live listing unusable is refused, and the
		// refusal rolls this write back.
		return s.gateIfLive(ctx, q, updated)
	})
	if err != nil {
		return sqlc.Listing{}, err
	}
	return updated, nil
}

// validate trims the text fields and reports what is out of range. It returns
// the cleaned input so the caller writes what was checked, not what arrived.
func validate(in PatchInput) (PatchInput, map[string]string) {
	fields := map[string]string{}
	out := in

	out.Title = trimmed(in.Title)
	out.Description = trimmed(in.Description)
	out.PropertyType = trimmed(in.PropertyType)
	out.RoomType = trimmed(in.RoomType)
	out.LocationAddress = trimmed(in.LocationAddress)
	out.LocationCity = trimmed(in.LocationCity)

	checkText(fields, "title", out.Title, MaxTitleLength)
	checkText(fields, "description", out.Description, MaxDescriptionLength)
	checkText(fields, "location_address", out.LocationAddress, MaxAddressLength)
	checkText(fields, "location_city", out.LocationCity, MaxCityLength)

	if out.PropertyType != nil && !propertyTypes[*out.PropertyType] {
		fields["property_type"] = "Choose one of the listed property types."
	}
	if out.RoomType != nil && !roomTypes[*out.RoomType] {
		fields["room_type"] = "Choose one of the listed room types."
	}

	checkInt16(fields, "guest_capacity", in.GuestCapacity, 1, 50, "Enter between 1 and 50 guests.")
	checkInt16(fields, "bedrooms", in.Bedrooms, 0, 50, "Enter between 0 and 50 bedrooms.")
	checkInt16(fields, "beds", in.Beds, 1, 50, "Enter between 1 and 50 beds.")

	if in.Bathrooms != nil && (*in.Bathrooms < 0.5 || *in.Bathrooms > 50) {
		fields["bathrooms"] = "Enter between 0.5 and 50 bathrooms."
	}

	// A nightly price of zero is an unfinished form, not a free night. A
	// cleaning fee or deposit of zero is a real answer: "I don't charge one".
	checkMoney(fields, "price_per_night_cents", in.PricePerNightCents, 1)
	checkMoney(fields, "cleaning_fee_cents", in.CleaningFeeCents, 0)
	checkMoney(fields, "security_deposit_cents", in.SecurityDepositCents, 0)

	if in.LocationLat != nil && (*in.LocationLat < -90 || *in.LocationLat > 90) {
		fields["location_lat"] = "That latitude is not on Earth."
	}
	if in.LocationLng != nil && (*in.LocationLng < -180 || *in.LocationLng > 180) {
		fields["location_lng"] = "That longitude is not on Earth."
	}

	return out, fields
}

func trimmed(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	return &t
}

func checkText(fields map[string]string, name string, v *string, max int) {
	if v == nil {
		return
	}
	if utf8.RuneCountInString(*v) > max {
		fields[name] = fmt.Sprintf("Keep this under %d characters.", max)
	}
}

func checkInt16(fields map[string]string, name string, v *int16, min, max int16, msg string) {
	if v == nil {
		return
	}
	if *v < min || *v > max {
		fields[name] = msg
	}
}

func checkMoney(fields map[string]string, name string, v *int64, min int64) {
	if v == nil {
		return
	}
	if *v < min {
		if min == 1 {
			fields[name] = "Enter an amount above zero."
		} else {
			fields[name] = "An amount cannot be negative."
		}
		return
	}
	if *v > MaxMoneyCents {
		fields[name] = "That amount is larger than Lunestay accepts."
	}
}
