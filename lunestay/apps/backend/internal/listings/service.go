// Package listings owns a host's places: creating them as drafts, editing
// them a field at a time, publishing them, and taking them down again.
//
// Every method takes the id of the host making the request, and every method
// answers ErrNotFound when the listing belongs to someone else. That is
// deliberate: a 403 would confirm the listing exists, and whose it is not.
package listings

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
)

// ErrNotFound covers both "no such listing" and "not yours". Callers must not
// be able to tell those apart.
var ErrNotFound = errors.New("listing not found")

// ErrNotADraft is returned when a published or unpublished listing is asked to
// do something only a draft may do.
var ErrNotADraft = errors.New("only a draft can be deleted")

// Service is the listings use-case layer.
type Service struct {
	q     *sqlc.Queries
	pool  *pgxpool.Pool
	store storage.Storage
	now   func() time.Time
}

// NewService builds the service.
func NewService(q *sqlc.Queries, pool *pgxpool.Pool, store storage.Storage, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: q, pool: pool, store: store, now: now}
}

// badOrder is the error for a photo ordering that does not name this
// listing's photos exactly.
func badOrder(message string) error {
	return httpx.Errorf(http.StatusBadRequest, "bad_photo_order", message)
}

// inTx runs fn inside a transaction with its own Queries, the same helper
// shape the auth package uses.
func (s *Service) inTx(ctx context.Context, fn func(*sqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CreateDraft starts an empty listing for a host.
func (s *Service) CreateDraft(ctx context.Context, hostID int64) (sqlc.Listing, error) {
	listing, err := s.q.CreateListing(ctx, hostID)
	if err != nil {
		return sqlc.Listing{}, fmt.Errorf("create listing: %w", err)
	}
	return listing, nil
}

// Get returns a listing its host owns.
func (s *Service) Get(ctx context.Context, id, hostID int64) (sqlc.Listing, error) {
	listing, err := s.q.GetListing(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Listing{}, ErrNotFound
		}
		return sqlc.Listing{}, fmt.Errorf("get listing: %w", err)
	}
	// The ownership test lives here rather than in the WHERE clause so the
	// service can tell "absent" from "not yours" while telling the caller the
	// same thing either way.
	if listing.HostID != hostID {
		return sqlc.Listing{}, ErrNotFound
	}
	return listing, nil
}

// ListForHost returns every listing a host owns, most recently touched first.
func (s *Service) ListForHost(ctx context.Context, hostID int64) ([]sqlc.Listing, error) {
	mine, err := s.q.ListListingsForHost(ctx, hostID)
	if err != nil {
		return nil, fmt.Errorf("list listings: %w", err)
	}
	return mine, nil
}

// DeleteDraft removes a draft outright. A listing that has ever been published
// is taken down with Unpublish instead, because phase 4 hangs bookings off it.
func (s *Service) DeleteDraft(ctx context.Context, id, hostID int64) error {
	listing, err := s.Get(ctx, id, hostID)
	if err != nil {
		return err
	}
	if listing.Status != "draft" {
		return ErrNotADraft
	}

	rows, err := s.q.DeleteListing(ctx, sqlc.DeleteListingParams{ID: id, HostID: hostID})
	if err != nil {
		return fmt.Errorf("delete listing: %w", err)
	}
	if rows == 0 {
		// Something changed the row between the read and the delete.
		return ErrNotFound
	}
	return nil
}
