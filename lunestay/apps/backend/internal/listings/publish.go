package listings

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
)

// IncompleteError says a listing is not ready to be published, and why. It
// carries every missing field at once: a host who fixes one thing and is
// refused again has been sent round a loop.
type IncompleteError struct {
	Missing map[string]string
}

func (e *IncompleteError) Error() string {
	names := make([]string, 0, len(e.Missing))
	for field := range e.Missing {
		names = append(names, field)
	}
	sort.Strings(names)
	return "listing is not ready to publish: " + strings.Join(names, ", ")
}

// gateIfLive refuses a change that would leave a published listing unusable.
//
// The gate is not a one-time door. A guest sees a listing as it is now, not as
// it was the day it went up, so emptying its title or deleting its last photo
// has to be refused exactly as publishing without them would be. Callers run
// this inside the transaction that made the change, so a refusal rolls the
// change back rather than reporting one state and storing another.
func (s *Service) gateIfLive(ctx context.Context, q *sqlc.Queries, l sqlc.Listing) error {
	if l.Status != "published" {
		return nil
	}

	photos, err := q.CountListingPhotos(ctx, l.ID)
	if err != nil {
		return fmt.Errorf("count photos: %w", err)
	}
	if missing := missingFor(l, int(photos)); len(missing) > 0 {
		return &IncompleteError{Missing: missing}
	}
	return nil
}

// Publish makes a listing live, if it is complete.
//
// The gate runs on every publish, including re-publishing something that was
// taken down: a host may have emptied a field or deleted the last photo while
// it was off.
func (s *Service) Publish(ctx context.Context, id, hostID int64) (sqlc.Listing, error) {
	listing, err := s.Get(ctx, id, hostID)
	if err != nil {
		return sqlc.Listing{}, err
	}

	photos, err := s.q.CountListingPhotos(ctx, id)
	if err != nil {
		return sqlc.Listing{}, fmt.Errorf("count photos: %w", err)
	}

	if missing := missingFor(listing, int(photos)); len(missing) > 0 {
		return sqlc.Listing{}, &IncompleteError{Missing: missing}
	}

	return s.setStatus(ctx, id, hostID, "published")
}

// Unpublish takes a listing down without losing anything. It becomes
// 'unpublished' rather than reverting to 'draft': it has been complete once,
// and a host putting it back up should not have to retrace the whole form.
func (s *Service) Unpublish(ctx context.Context, id, hostID int64) (sqlc.Listing, error) {
	if _, err := s.Get(ctx, id, hostID); err != nil {
		return sqlc.Listing{}, err
	}
	return s.setStatus(ctx, id, hostID, "unpublished")
}

func (s *Service) setStatus(ctx context.Context, id, hostID int64, status string) (sqlc.Listing, error) {
	updated, err := s.q.SetListingStatus(ctx, sqlc.SetListingStatusParams{
		ID: id, HostID: hostID, Status: status,
	})
	if err != nil {
		return sqlc.Listing{}, fmt.Errorf("set listing status: %w", err)
	}
	return updated, nil
}
