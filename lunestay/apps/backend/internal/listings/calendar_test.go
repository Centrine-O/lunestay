package listings_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

// amenityIDs returns the first n seeded amenity ids.
func amenityIDs(t *testing.T, svc *listings.Service, n int) []int64 {
	t.Helper()
	all, err := svc.ListAmenities(context.Background())
	if err != nil {
		t.Fatalf("ListAmenities: %v", err)
	}
	if len(all) < n {
		t.Fatalf("only %d amenities are seeded, want at least %d", len(all), n)
	}
	ids := make([]int64, n)
	for i := 0; i < n; i++ {
		ids[i] = all[i].ID
	}
	return ids
}

func TestListAmenitiesReturnsTheSeededList(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t)

	all, err := svc.ListAmenities(ctx)
	if err != nil {
		t.Fatalf("ListAmenities: %v", err)
	}
	if len(all) < 15 {
		t.Fatalf("got %d amenities, want the seeded list", len(all))
	}
	for _, a := range all {
		if a.Category == "" {
			t.Errorf("amenity %q has no category", a.Name)
		}
	}
}

func TestSetAmenitiesReplacesTheSet(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "amen-set@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	ids := amenityIDs(t, svc, 3)

	if err := svc.SetAmenities(ctx, draft.ID, hostID, []int64{ids[0], ids[1]}); err != nil {
		t.Fatalf("first SetAmenities: %v", err)
	}
	if err := svc.SetAmenities(ctx, draft.ID, hostID, []int64{ids[1], ids[2]}); err != nil {
		t.Fatalf("second SetAmenities: %v", err)
	}

	got, err := svc.AmenityIDs(ctx, draft.ID)
	if err != nil {
		t.Fatalf("AmenityIDs: %v", err)
	}
	want := map[int64]bool{ids[1]: true, ids[2]: true}
	if len(got) != 2 {
		t.Fatalf("got %v, want exactly two amenities", got)
	}
	for _, id := range got {
		if !want[id] {
			t.Errorf("amenity %d should have been replaced", id)
		}
	}
}

// Amenities are a fixed list because phase 3 filters on them. An id that is
// not on the list is a client bug or an attack, not a new amenity.
func TestSetAmenitiesRejectsUnknownID(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "amen-unknown@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	ids := amenityIDs(t, svc, 1)
	if err := svc.SetAmenities(ctx, draft.ID, hostID, []int64{ids[0]}); err != nil {
		t.Fatalf("SetAmenities: %v", err)
	}

	if err := svc.SetAmenities(ctx, draft.ID, hostID, []int64{ids[0], 999999}); err == nil {
		t.Fatal("SetAmenities accepted an amenity that does not exist")
	}

	// And the earlier set survived.
	got, _ := svc.AmenityIDs(ctx, draft.ID)
	if len(got) != 1 || got[0] != ids[0] {
		t.Errorf("got %v, want the previous set intact", got)
	}
}

func TestSetAmenitiesRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "amen-owner@x.com")
	b := host(t, pool, "amen-stranger@x.com")
	draft, _ := svc.CreateDraft(ctx, a)

	ids := amenityIDs(t, svc, 1)
	if err := svc.SetAmenities(ctx, draft.ID, b, ids); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// Blocking a date twice is what a host does by double-tapping. It is the same
// request, not an error.
func TestBlockDatesIsIdempotent(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "cal-idem@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	d := day(2027, time.March, 14)
	for i := 0; i < 2; i++ {
		if err := svc.SetBlockedDates(ctx, draft.ID, hostID, []time.Time{d}, nil); err != nil {
			t.Fatalf("SetBlockedDates (call %d): %v", i+1, err)
		}
	}

	got, err := svc.BlockedDates(ctx, draft.ID, hostID, day(2027, time.March, 1), day(2027, time.March, 31))
	if err != nil {
		t.Fatalf("BlockedDates: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d blocked dates, want 1: %v", len(got), got)
	}
	if !got[0].Equal(d) {
		t.Errorf("got %v, want %v", got[0], d)
	}
}

func TestUnblockRemovesOnlyWhatIsNamed(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "cal-unblock@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	first, second := day(2027, time.April, 2), day(2027, time.April, 3)
	if err := svc.SetBlockedDates(ctx, draft.ID, hostID,
		[]time.Time{first, second}, nil); err != nil {
		t.Fatalf("block: %v", err)
	}
	if err := svc.SetBlockedDates(ctx, draft.ID, hostID,
		nil, []time.Time{first}); err != nil {
		t.Fatalf("unblock: %v", err)
	}

	got, _ := svc.BlockedDates(ctx, draft.ID, hostID, day(2027, time.April, 1), day(2027, time.April, 30))
	if len(got) != 1 || !got[0].Equal(second) {
		t.Fatalf("got %v, want only %v", got, second)
	}
}

// A host asking for March means the whole of March, the 1st and the 31st
// included.
func TestBlockedDatesRangeIsInclusive(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "cal-range@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	from, to := day(2027, time.May, 1), day(2027, time.May, 31)
	outside := day(2027, time.June, 1)
	if err := svc.SetBlockedDates(ctx, draft.ID, hostID,
		[]time.Time{from, to, outside}, nil); err != nil {
		t.Fatalf("block: %v", err)
	}

	got, _ := svc.BlockedDates(ctx, draft.ID, hostID, from, to)
	if len(got) != 2 {
		t.Fatalf("got %v, want both ends of the range and nothing outside it", got)
	}
	if !got[0].Equal(from) || !got[1].Equal(to) {
		t.Errorf("got %v, want %v and %v", got, from, to)
	}
}

func TestCalendarRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "cal-owner@x.com")
	b := host(t, pool, "cal-stranger@x.com")
	draft, _ := svc.CreateDraft(ctx, a)

	d := day(2027, time.July, 4)
	if err := svc.SetBlockedDates(ctx, draft.ID, b, []time.Time{d}, nil); !errors.Is(err, listings.ErrNotFound) {
		t.Errorf("SetBlockedDates: err = %v, want ErrNotFound", err)
	}
	if _, err := svc.BlockedDates(ctx, draft.ID, b, d, d); !errors.Is(err, listings.ErrNotFound) {
		t.Errorf("BlockedDates: err = %v, want ErrNotFound", err)
	}
}

// --- over HTTP -------------------------------------------------------------

// The editor loads the amenity list before anything has been saved, so this
// one sits behind RequireUser rather than RequireHost.
func TestAmenitiesEndpointIsOpenToAnySignedInUser(t *testing.T) {
	api := apitest.New(t)
	guest := api.SignupAndVerify("amen-http@x.com")

	resp := guest.Get("/api/v1/amenities")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	items, ok := resp.Body["amenities"].([]any)
	if !ok || len(items) < 15 {
		t.Fatalf("body = %s, want the seeded amenity list", resp.Raw)
	}
}

func TestSetAmenitiesOverHTTP(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "amen-http-set@x.com")
	id := createListing(t, c)

	all := c.Get("/api/v1/amenities")
	items := all.Body["amenities"].([]any)
	first := int64(items[0].(map[string]any)["id"].(float64))
	second := int64(items[1].(map[string]any)["id"].(float64))

	resp := c.Put(fmt.Sprintf("/api/v1/listings/%d/amenities", id),
		map[string]any{"amenity_ids": []int64{first, second}})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	got, ok := resp.Body["amenity_ids"].([]any)
	if !ok || len(got) != 2 {
		t.Fatalf("amenity_ids = %v, want two", resp.Body["amenity_ids"])
	}
}

func TestBlockedDatesOverHTTP(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "cal-http@x.com")
	id := createListing(t, c)

	put := c.Put(fmt.Sprintf("/api/v1/listings/%d/blocked-dates", id), map[string]any{
		"block": []string{"2027-08-10", "2027-08-11"},
	})
	if put.Status != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200; body %s", put.Status, put.Raw)
	}

	get := c.Get(fmt.Sprintf("/api/v1/listings/%d/blocked-dates?from=2027-08-01&to=2027-08-31", id))
	if get.Status != http.StatusOK {
		t.Fatalf("GET status = %d, want 200; body %s", get.Status, get.Raw)
	}
	dates, ok := get.Body["dates"].([]any)
	if !ok || len(dates) != 2 {
		t.Fatalf("dates = %v, want two", get.Body["dates"])
	}
	if dates[0] != "2027-08-10" {
		t.Errorf("dates[0] = %v, want 2027-08-10", dates[0])
	}
}

func TestBlockedDatesRejectsBadRange(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "cal-http-bad@x.com")
	id := createListing(t, c)

	resp := c.Get(fmt.Sprintf("/api/v1/listings/%d/blocked-dates?from=nonsense&to=2027-08-31", id))
	if resp.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body %s", resp.Status, resp.Raw)
	}
}
