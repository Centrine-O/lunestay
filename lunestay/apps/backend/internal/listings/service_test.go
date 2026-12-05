package listings_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

// newService builds a service on the test database, with photo storage in a
// directory that goes away with the test.
func newService(t *testing.T) (*listings.Service, *pgxpool.Pool) {
	t.Helper()
	svc, pool, _ := newServiceWithStorage(t)
	return svc, pool
}

// newServiceWithStorage also hands back the store, for tests that check what
// did or did not reach the disk.
func newServiceWithStorage(t *testing.T) (*listings.Service, *pgxpool.Pool, *storage.Filesystem) {
	t.Helper()
	pool := testutil.DB(t)
	store, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatalf("NewFilesystem: %v", err)
	}
	return listings.NewService(sqlc.New(pool), pool, store, time.Now), pool, store
}

// host inserts a verified host and returns their id.
func host(t *testing.T, pool *pgxpool.Pool, email string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash, first_name, last_name, is_host, email_verified_at)
		 VALUES ($1, 'hash', 'Ann', 'Mwangi', true, now()) RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("insert host %s: %v", email, err)
	}
	return id
}

func TestCreateDraftStartsEmpty(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "create@x.com")

	listing, err := svc.CreateDraft(ctx, hostID)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	if listing.Status != "draft" {
		t.Errorf("Status = %q, want draft", listing.Status)
	}
	if listing.HostID != hostID {
		t.Errorf("HostID = %d, want %d", listing.HostID, hostID)
	}
	if listing.Title != nil {
		t.Errorf("Title = %v, want nil - a new draft has nothing in it yet", *listing.Title)
	}
	if listing.Currency != "KES" {
		t.Errorf("Currency = %q, want KES", listing.Currency)
	}
}

// Review Focus 1: another host's listing is not found, not forbidden. A 403
// would confirm the listing exists.
func TestGetRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "owner@x.com")
	b := host(t, pool, "stranger@x.com")

	mine, err := svc.CreateDraft(ctx, a)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}

	if _, err := svc.Get(ctx, mine.ID, a); err != nil {
		t.Fatalf("the owner should be able to read it: %v", err)
	}
	if _, err := svc.Get(ctx, mine.ID, b); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound for a stranger", err)
	}
}

func TestGetMissingListingIsNotFound(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "missing@x.com")

	if _, err := svc.Get(ctx, 999999, hostID); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListForHostReturnsOnlyMine(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "list-a@x.com")
	b := host(t, pool, "list-b@x.com")

	for _, id := range []int64{a, a, b, b} {
		if _, err := svc.CreateDraft(ctx, id); err != nil {
			t.Fatalf("CreateDraft: %v", err)
		}
	}

	for _, id := range []int64{a, b} {
		mine, err := svc.ListForHost(ctx, id)
		if err != nil {
			t.Fatalf("ListForHost(%d): %v", id, err)
		}
		if len(mine) != 2 {
			t.Fatalf("host %d sees %d listings, want 2", id, len(mine))
		}
		for _, l := range mine {
			if l.HostID != id {
				t.Errorf("host %d was shown a listing owned by %d", id, l.HostID)
			}
		}
	}
}

func TestDeleteDraftRemovesIt(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "delete@x.com")

	draft, err := svc.CreateDraft(ctx, hostID)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	if err := svc.DeleteDraft(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("DeleteDraft: %v", err)
	}
	if _, err := svc.Get(ctx, draft.ID, hostID); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound after deleting", err)
	}
}

func TestDeleteDraftRefusesAnotherHost(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	a := host(t, pool, "del-owner@x.com")
	b := host(t, pool, "del-stranger@x.com")

	draft, err := svc.CreateDraft(ctx, a)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	if err := svc.DeleteDraft(ctx, draft.ID, b); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := svc.Get(ctx, draft.ID, a); err != nil {
		t.Fatalf("the listing should still be there: %v", err)
	}
}

// A published listing is something phase 4 will hang bookings off and phase 5
// reviews off those. It comes down by being unpublished, never by vanishing.
func TestDeleteDraftRefusesPublished(t *testing.T) {
	ctx := context.Background()
	svc, pool := newService(t)
	hostID := host(t, pool, "del-published@x.com")

	draft, err := svc.CreateDraft(ctx, hostID)
	if err != nil {
		t.Fatalf("CreateDraft: %v", err)
	}
	publish(t, pool, draft.ID)

	if err := svc.DeleteDraft(ctx, draft.ID, hostID); err == nil {
		t.Fatal("deleting a published listing should fail")
	}
	if _, err := svc.Get(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("the published listing should still be there: %v", err)
	}
}

// publish fills a draft and marks it published, straight through SQL: the
// service's own publish path arrives in a later task.
func publish(t *testing.T, pool *pgxpool.Pool, id int64) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		UPDATE listings SET
			status = 'published',
			title = 'Quiet garden cottage in Karen',
			description = 'A calm place to work and sleep.',
			property_type = 'house',
			room_type = 'entire_place',
			guest_capacity = 4,
			location_lat = -1.3382,
			location_lng = 36.7073,
			location_address = '12 Marula Lane',
			price_per_night_cents = 450000
		WHERE id = $1`, id)
	if err != nil {
		t.Fatalf("publish listing %d: %v", id, err)
	}
}
