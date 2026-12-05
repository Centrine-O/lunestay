package listings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
)

// A published listing is what a guest sees now, not what it was on the day it
// went up. The gate is not a one-time door: these tests pin it to every write
// that could make a live listing unusable.

// publishedListing brings a draft all the way to published, with one photo.
func publishedListing(t *testing.T, svc *listings.Service, hostID int64, upload func(int64)) int64 {
	t.Helper()
	ctx := context.Background()

	draft, err := svc.CreateDraft(ctx, hostID)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	fill(t, svc, draft.ID, hostID)
	upload(draft.ID)

	if _, err := svc.Publish(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	return draft.ID
}

func TestPatchCannotEmptyALiveListing(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "live-empty@x.com")
	id := publishedListing(t, svc, hostID, func(listingID int64) {
		upload(t, svc, listingID, hostID, "a.png", pngBytes(64))
	})

	_, err := svc.Patch(ctx, id, hostID, listings.PatchInput{Title: ptr("   ")})

	var incomplete *listings.IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want *IncompleteError", err)
	}
	if _, ok := incomplete.Missing["title"]; !ok {
		t.Errorf("Missing has no title: %v", incomplete.Missing)
	}

	// The refusal has to roll the write back, or the listing is live and
	// titleless whatever the API answered.
	after, err := svc.Get(ctx, id, hostID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if after.Title == nil || *after.Title != "Quiet garden cottage in Karen" {
		t.Errorf("Title = %v, want the refused edit rolled back", after.Title)
	}
	if after.Status != "published" {
		t.Errorf("Status = %q, want published", after.Status)
	}
}

// Refusing the dangerous edit must not refuse the ordinary one.
func TestPatchStillEditsALiveListing(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "live-edit@x.com")
	id := publishedListing(t, svc, hostID, func(listingID int64) {
		upload(t, svc, listingID, hostID, "a.png", pngBytes(64))
	})

	updated, err := svc.Patch(ctx, id, hostID, listings.PatchInput{
		Title: ptr("Quiet garden cottage, newly painted"),
	})
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if updated.Title == nil || *updated.Title != "Quiet garden cottage, newly painted" {
		t.Errorf("Title = %v, want the new one", updated.Title)
	}
	if updated.Status != "published" {
		t.Errorf("Status = %q, want it still published", updated.Status)
	}
}

func TestDeletingTheLastPhotoOfALiveListingIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "live-photo@x.com")

	var photoID int64
	id := publishedListing(t, svc, hostID, func(listingID int64) {
		photoID = upload(t, svc, listingID, hostID, "only.png", pngBytes(64))
	})

	err := svc.DeletePhoto(ctx, id, hostID, photoID)

	var incomplete *listings.IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want *IncompleteError", err)
	}
	if _, ok := incomplete.Missing["photos"]; !ok {
		t.Errorf("Missing has no photos: %v", incomplete.Missing)
	}

	photos, err := svc.Photos(ctx, id, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	if len(photos) != 1 {
		t.Errorf("photos = %d, want the refused delete rolled back", len(photos))
	}
}

// The first photo is the cover. Deleting one closes the gap rather than
// leaving a listing with photos and no cover, or two photos at position 1.
func TestDeletingTheCoverPromotesTheNextPhoto(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "cover-promote@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	first := upload(t, svc, draft.ID, hostID, "a.png", pngBytes(64))
	second := upload(t, svc, draft.ID, hostID, "b.png", pngBytes(64))
	third := upload(t, svc, draft.ID, hostID, "c.png", pngBytes(64))

	if err := svc.DeletePhoto(ctx, draft.ID, hostID, first); err != nil {
		t.Fatalf("DeletePhoto: %v", err)
	}

	photos, err := svc.Photos(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	if len(photos) != 2 {
		t.Fatalf("photos = %d, want 2", len(photos))
	}
	if photos[0].ID != second || photos[1].ID != third {
		t.Errorf("order = %d, %d; want %d, %d", photos[0].ID, photos[1].ID, second, third)
	}
	if !photos[0].IsCover {
		t.Errorf("photo %d is not the cover; a listing with photos must have one", photos[0].ID)
	}
	if photos[1].IsCover {
		t.Errorf("photo %d is a second cover", photos[1].ID)
	}
	for i, p := range photos {
		if int(p.SortOrder) != i {
			t.Errorf("photo %d sort_order = %d, want %d", p.ID, p.SortOrder, i)
		}
	}
}

// After a delete the next upload must not land on a position another photo
// already holds.
func TestUploadAfterADeleteTakesTheNextPosition(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "position-reuse@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	first := upload(t, svc, draft.ID, hostID, "a.png", pngBytes(64))
	upload(t, svc, draft.ID, hostID, "b.png", pngBytes(64))
	if err := svc.DeletePhoto(ctx, draft.ID, hostID, first); err != nil {
		t.Fatalf("DeletePhoto: %v", err)
	}

	upload(t, svc, draft.ID, hostID, "c.png", pngBytes(64))

	photos, err := svc.Photos(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	seen := map[int16]bool{}
	for _, p := range photos {
		if seen[p.SortOrder] {
			t.Fatalf("two photos share sort_order %d", p.SortOrder)
		}
		seen[p.SortOrder] = true
	}
}
