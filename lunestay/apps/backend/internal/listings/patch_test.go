package listings_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
)

func ptr[T any](v T) *T { return &v }

// fieldsOf returns the per-field messages of a validation error.
func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var apiErr *httpx.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want an *httpx.Error", err)
	}
	if apiErr.Code != "validation_failed" {
		t.Fatalf("code = %q, want validation_failed", apiErr.Code)
	}
	return apiErr.Fields
}

// Review Focus 2: autosave sends one section at a time. A patch that mentions
// only the title must not blank the description the host wrote a minute ago.
func TestPatchLeavesOmittedFieldsAlone(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-omit@x.com")

	draft, err := svc.CreateDraft(ctx, hostID)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}

	if _, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{
		Title:       ptr("Quiet garden cottage"),
		Description: ptr("A calm place to work and sleep."),
		Beds:        ptr(int16(3)),
	}); err != nil {
		t.Fatalf("first patch: %v", err)
	}

	after, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{
		Title: ptr("Quiet garden cottage in Karen"),
	})
	if err != nil {
		t.Fatalf("second patch: %v", err)
	}

	if after.Title == nil || *after.Title != "Quiet garden cottage in Karen" {
		t.Errorf("Title = %v, want the new one", after.Title)
	}
	if after.Description == nil || *after.Description != "A calm place to work and sleep." {
		t.Errorf("Description = %v, want it untouched by a patch that did not mention it", after.Description)
	}
	if after.Beds == nil || *after.Beds != 3 {
		t.Errorf("Beds = %v, want it untouched", after.Beds)
	}
}

// Review Focus 5: price is money. Zero is not a free night, it is an unfinished
// form, and the table refuses it too.
func TestPatchRejectsZeroPrice(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-zero@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{PricePerNightCents: ptr(int64(0))})
	if _, ok := fieldsOf(t, err)["price_per_night_cents"]; !ok {
		t.Fatalf("want a message on price_per_night_cents, got %v", fieldsOf(t, err))
	}
}

func TestPatchRejectsNegativePrice(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-neg@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{PricePerNightCents: ptr(int64(-1))})
	if _, ok := fieldsOf(t, err)["price_per_night_cents"]; !ok {
		t.Fatalf("want a message on price_per_night_cents, got %v", fieldsOf(t, err))
	}
}

// Review Focus 5: a draft with no price at all is normal - the host has not
// reached that section yet.
func TestPatchAcceptsAbsentPrice(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-absent@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	after, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{Title: ptr("Just a title")})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if after.PricePerNightCents != nil {
		t.Errorf("PricePerNightCents = %v, want nil", *after.PricePerNightCents)
	}
}

// Review Focus 5: a number past the sane range is a typo or an attack, not a
// listing at ten billion shillings a night.
func TestPatchRejectsOversizedPrice(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-huge@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := svc.Patch(ctx, draft.ID, hostID,
		listings.PatchInput{PricePerNightCents: ptr(int64(100_000_000_00 + 1))})
	if _, ok := fieldsOf(t, err)["price_per_night_cents"]; !ok {
		t.Fatalf("want a message on price_per_night_cents, got %v", fieldsOf(t, err))
	}
}

// A cleaning fee of zero is a real answer - "I do not charge one" - unlike a
// nightly price of zero.
func TestPatchAcceptsZeroCleaningFee(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-fee@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	after, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{CleaningFeeCents: ptr(int64(0))})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if after.CleaningFeeCents == nil || *after.CleaningFeeCents != 0 {
		t.Errorf("CleaningFeeCents = %v, want 0", after.CleaningFeeCents)
	}
}

func TestPatchTrimsAndCapsText(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-text@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	after, err := svc.Patch(ctx, draft.ID, hostID,
		listings.PatchInput{Title: ptr("   Quiet garden cottage   ")})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if after.Title == nil || *after.Title != "Quiet garden cottage" {
		t.Errorf("Title = %q, want it trimmed", *after.Title)
	}

	_, err = svc.Patch(ctx, draft.ID, hostID,
		listings.PatchInput{Title: ptr(strings.Repeat("a", 200))})
	if _, ok := fieldsOf(t, err)["title"]; !ok {
		t.Fatalf("want a message on title for 200 characters, got %v", fieldsOf(t, err))
	}
}

func TestPatchRejectsOutOfRangeCoordinates(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-geo@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := svc.Patch(ctx, draft.ID, hostID, listings.PatchInput{
		LocationLat: ptr(91.0),
		LocationLng: ptr(-181.0),
	})
	f := fieldsOf(t, err)
	if _, ok := f["location_lat"]; !ok {
		t.Errorf("want a message on location_lat, got %v", f)
	}
	if _, ok := f["location_lng"]; !ok {
		t.Errorf("want a message on location_lng, got %v", f)
	}
}

// Review Focus 1.
func TestPatchRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "patch-owner@x.com")
	b := host(t, pool, "patch-stranger@x.com")
	draft, _ := svc.CreateDraft(ctx, a)

	_, err := svc.Patch(ctx, draft.ID, b, listings.PatchInput{Title: ptr("Mine now")})
	if !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// The country is the server's to write, not the host's to choose: Lunestay is
// a Kenyan marketplace and phase 3 searches it as one.
func TestPatchKeepsCountryAsKenya(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "patch-country@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	after, err := svc.Patch(ctx, draft.ID, hostID,
		listings.PatchInput{LocationCity: ptr("Nairobi")})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if after.LocationCountry != "Kenya" {
		t.Errorf("LocationCountry = %q, want Kenya", after.LocationCountry)
	}
}
