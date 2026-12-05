package listings_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

// fill brings a draft up to everything the gate asks for except photos.
func fill(t *testing.T, svc *listings.Service, id, hostID int64) {
	t.Helper()
	_, err := svc.Patch(context.Background(), id, hostID, listings.PatchInput{
		Title:              ptr("Quiet garden cottage in Karen"),
		Description:        ptr("A calm place to work and sleep."),
		PropertyType:       ptr("cottage"),
		RoomType:           ptr("entire_place"),
		GuestCapacity:      ptr(int16(4)),
		LocationLat:        ptr(-1.3382),
		LocationLng:        ptr(36.7073),
		LocationAddress:    ptr("12 Marula Lane"),
		PricePerNightCents: ptr(int64(450000)),
	})
	if err != nil {
		t.Fatalf("fill draft: %v", err)
	}
}

// insertPhoto puts a photo row on a listing and returns its id. Uploads arrive
// in a later task; these tests are about the gate, not about storage.
func insertPhoto(t *testing.T, pool *pgxpool.Pool, listingID int64) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO listing_photos (listing_id, url, key, is_cover)
		VALUES ($1, '/api/v1/photos/listings/x/a.jpg', 'listings/x/a.jpg', true)
		RETURNING id`, listingID).Scan(&id)
	if err != nil {
		t.Fatalf("insert photo: %v", err)
	}
	return id
}

// Review Focus 3: the gate names everything that is missing, in one answer.
// A host who fixes one thing and is refused again has been sent round a loop.
func TestPublishRefusesIncompleteDraft(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "pub-incomplete@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := svc.Publish(ctx, draft.ID, hostID)

	var incomplete *listings.IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want *IncompleteError", err)
	}
	for _, field := range []string{"title", "description", "price_per_night_cents", "photos"} {
		if _, ok := incomplete.Missing[field]; !ok {
			t.Errorf("Missing has no %s: %v", field, incomplete.Missing)
		}
	}

	after, err := svc.Get(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if after.Status != "draft" {
		t.Errorf("Status = %q, want it still draft after a refused publish", after.Status)
	}
}

// Review Focus 3: a draft that has everything but a photo is still refused,
// and the one thing missing is the one thing named.
func TestPublishRefusesDraftWithoutPhotos(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "pub-nophoto@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)
	fill(t, svc, draft.ID, hostID)

	_, err := svc.Publish(ctx, draft.ID, hostID)

	var incomplete *listings.IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want *IncompleteError", err)
	}
	if len(incomplete.Missing) != 1 {
		t.Fatalf("Missing = %v, want only photos", incomplete.Missing)
	}
	if _, ok := incomplete.Missing["photos"]; !ok {
		t.Errorf("Missing = %v, want photos", incomplete.Missing)
	}
}

func TestPublishSucceedsWhenComplete(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "pub-ok@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)
	fill(t, svc, draft.ID, hostID)
	insertPhoto(t, pool, draft.ID)

	published, err := svc.Publish(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if published.Status != "published" {
		t.Errorf("Status = %q, want published", published.Status)
	}
}

// Unpublishing is how a listing comes down. It keeps everything, because the
// host will almost always put it back up.
func TestUnpublishKeepsTheData(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "unpub@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)
	fill(t, svc, draft.ID, hostID)
	insertPhoto(t, pool, draft.ID)
	if _, err := svc.Publish(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	down, err := svc.Unpublish(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Unpublish: %v", err)
	}
	if down.Status != "unpublished" {
		t.Errorf("Status = %q, want unpublished", down.Status)
	}
	if down.Title == nil || *down.Title != "Quiet garden cottage in Karen" {
		t.Errorf("Title = %v, want it kept", down.Title)
	}
	if down.PricePerNightCents == nil || *down.PricePerNightCents != 450000 {
		t.Errorf("price = %v, want it kept", down.PricePerNightCents)
	}

	// And it goes back up without retracing the whole form.
	up, err := svc.Publish(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("re-Publish: %v", err)
	}
	if up.Status != "published" {
		t.Errorf("Status = %q, want published again", up.Status)
	}
}

// Re-publishing runs the gate again: a host may have emptied something while
// the listing was down.
func TestRepublishRunsTheGateAgain(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "repub@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)
	fill(t, svc, draft.ID, hostID)
	photoID := insertPhoto(t, pool, draft.ID)
	if _, err := svc.Publish(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if _, err := svc.Unpublish(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("Unpublish: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM listing_photos WHERE id = $1`, photoID); err != nil {
		t.Fatalf("delete photo: %v", err)
	}

	_, err := svc.Publish(ctx, draft.ID, hostID)
	var incomplete *listings.IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want *IncompleteError once the photo is gone", err)
	}
}

func TestPublishRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "pub-owner@x.com")
	b := host(t, pool, "pub-stranger@x.com")
	draft, _ := svc.CreateDraft(ctx, a)
	fill(t, svc, draft.ID, a)
	insertPhoto(t, pool, draft.ID)

	if _, err := svc.Publish(ctx, draft.ID, b); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// Review Focus 3: the table is the floor under the service's check. If some
// later code path ever skips the gate, the database still refuses.
func TestDatabaseRefusesIncompletePublish(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "pub-db@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	_, err := pool.Exec(ctx, `UPDATE listings SET status = 'published' WHERE id = $1`, draft.ID)
	if err == nil {
		t.Fatal("the database let an incomplete listing be published")
	}
}

// Review Focus 3, over HTTP: the host sees 422 and a field list they can act on.
func TestPublishHTTPReturns422WithFields(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "pub-http@x.com")
	id := createListing(t, c)

	resp := c.Post(fmt.Sprintf("/api/v1/listings/%d/publish", id), nil)
	if resp.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "incomplete" {
		t.Errorf("code = %q, want incomplete", resp.ErrCode())
	}
	for _, field := range []string{"title", "price_per_night_cents", "photos"} {
		if resp.ErrField(field) == "" {
			t.Errorf("no message for %s in %s", field, resp.Raw)
		}
	}
}

func TestPublishHTTPRefusesAnotherHost(t *testing.T) {
	api := apitest.New(t)
	owner := hostClient(t, api, "pub-http-owner@x.com")
	stranger := hostClient(t, api, "pub-http-stranger@x.com")
	id := createListing(t, owner)

	resp := stranger.Post(fmt.Sprintf("/api/v1/listings/%d/publish", id), nil)
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", resp.Status, resp.Raw)
	}
}
