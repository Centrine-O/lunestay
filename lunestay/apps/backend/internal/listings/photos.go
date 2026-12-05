package listings

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
)

// Photo limits.
const (
	// MaxPhotosPerListing is enough for a generous tour of a place and few
	// enough that a listing page stays loadable on a Kenyan mobile connection.
	MaxPhotosPerListing = 20

	// MaxPhotoBytes is 10 MB, comfortably above a modern phone photo.
	MaxPhotoBytes int64 = 10 << 20
)

var (
	// ErrUnsupportedMedia means the bytes are not a photo, whatever the file
	// was called.
	ErrUnsupportedMedia = errors.New("that file is not a JPEG, PNG or WebP image")

	// ErrFileTooLarge means the upload exceeded MaxPhotoBytes.
	ErrFileTooLarge = errors.New("that photo is too large")

	// ErrTooManyPhotos means the listing already holds MaxPhotosPerListing.
	ErrTooManyPhotos = errors.New("this listing already has the maximum number of photos")
)

// allowedTypes maps a sniffed content type to the extension its key gets.
// The extension comes from the bytes, never from the uploaded file's name.
var allowedTypes = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

// AddPhoto stores an uploaded photo and records it against a listing.
//
// declaredSize is what the client said; it is used only to refuse an obviously
// oversized upload early. The real limit is enforced on the bytes actually
// read, because a client chooses what it declares.
func (s *Service) AddPhoto(ctx context.Context, listingID, hostID int64,
	filename string, declaredSize int64, r io.Reader) (sqlc.ListingPhoto, error) {

	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return sqlc.ListingPhoto{}, err
	}

	existing, err := s.q.ListPhotosForListing(ctx, listingID)
	if err != nil {
		return sqlc.ListingPhoto{}, fmt.Errorf("list photos: %w", err)
	}
	if len(existing) >= MaxPhotosPerListing {
		return sqlc.ListingPhoto{}, ErrTooManyPhotos
	}
	if declaredSize > MaxPhotoBytes {
		return sqlc.ListingPhoto{}, ErrFileTooLarge
	}

	// Read one byte past the limit: if it arrives, the upload is too large.
	// Nothing is written to storage until the whole file is in hand and has
	// been identified, so a refused upload leaves nothing behind.
	content, err := io.ReadAll(io.LimitReader(r, MaxPhotoBytes+1))
	if err != nil {
		return sqlc.ListingPhoto{}, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(content)) > MaxPhotoBytes {
		return sqlc.ListingPhoto{}, ErrFileTooLarge
	}

	// The file name is a claim; the bytes are the evidence.
	contentType := http.DetectContentType(content)
	ext, ok := allowedTypes[contentType]
	if !ok {
		return sqlc.ListingPhoto{}, ErrUnsupportedMedia
	}

	key, err := photoKey(listingID, ext)
	if err != nil {
		return sqlc.ListingPhoto{}, err
	}
	if err := s.store.Put(ctx, key, contentType, bytes.NewReader(content)); err != nil {
		return sqlc.ListingPhoto{}, fmt.Errorf("store photo: %w", err)
	}

	photo, err := s.q.InsertListingPhoto(ctx, sqlc.InsertListingPhotoParams{
		ListingID: listingID,
		Url:       PhotoURL(key),
		Key:       key,
		SortOrder: int16(len(existing)),
		// The first photo a host adds is the one a guest sees first, without
		// their having to pick one.
		IsCover: len(existing) == 0,
	})
	if err != nil {
		// The row is what makes the bytes reachable; orphaned bytes are worse
		// than none.
		_ = s.store.Delete(ctx, key)
		return sqlc.ListingPhoto{}, fmt.Errorf("insert photo: %w", err)
	}
	return photo, nil
}

// Photos returns a listing's photos in display order.
func (s *Service) Photos(ctx context.Context, listingID, hostID int64) ([]sqlc.ListingPhoto, error) {
	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return nil, err
	}
	photos, err := s.q.ListPhotosForListing(ctx, listingID)
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	return photos, nil
}

// ReorderPhotos rewrites the order of a listing's photos and makes the first
// one the cover.
//
// photoIDs must name exactly the listing's photos, each once. A partial list
// would leave the rest at stale positions, and an id from another listing is
// an attempt to adopt it.
func (s *Service) ReorderPhotos(ctx context.Context, listingID, hostID int64, photoIDs []int64) error {
	if _, err := s.Get(ctx, listingID, hostID); err != nil {
		return err
	}

	existing, err := s.q.ListPhotosForListing(ctx, listingID)
	if err != nil {
		return fmt.Errorf("list photos: %w", err)
	}

	mine := make(map[int64]bool, len(existing))
	for _, p := range existing {
		mine[p.ID] = true
	}
	if len(photoIDs) != len(existing) {
		return badOrder("Send every photo of this listing, once each.")
	}
	seen := make(map[int64]bool, len(photoIDs))
	for _, id := range photoIDs {
		if !mine[id] || seen[id] {
			return badOrder("That isn't a photo of this listing.")
		}
		seen[id] = true
	}

	// One transaction: the partial unique index on is_cover means a half-done
	// reorder could leave two covers, which the database would refuse anyway.
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := q.ClearPhotoCovers(ctx, listingID); err != nil {
			return fmt.Errorf("clear covers: %w", err)
		}
		for position, id := range photoIDs {
			rows, err := q.SetPhotoPosition(ctx, sqlc.SetPhotoPositionParams{
				ID:        id,
				ListingID: listingID,
				SortOrder: int16(position),
				IsCover:   position == 0,
			})
			if err != nil {
				return fmt.Errorf("set photo position: %w", err)
			}
			if rows == 0 {
				return ErrNotFound
			}
		}
		return nil
	})
}

// DeletePhoto removes a photo from a listing, and its bytes from storage.
//
// Removing one closes the gap behind it: positions are renumbered and the
// first remaining photo becomes the cover. A listing with photos and no cover
// would show a guest a grey rectangle, and a gap in the order would hand the
// next upload a position another photo already holds.
func (s *Service) DeletePhoto(ctx context.Context, listingID, hostID, photoID int64) error {
	listing, err := s.Get(ctx, listingID, hostID)
	if err != nil {
		return err
	}

	var key string
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		photo, err := q.DeleteListingPhoto(ctx, sqlc.DeleteListingPhotoParams{
			ID: photoID, ListingID: listingID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("delete photo: %w", err)
		}
		key = photo.Key

		if err := renumberPhotos(ctx, q, listingID); err != nil {
			return err
		}
		// Deleting the last photo of a live listing is refused, as publishing
		// without one would be.
		return s.gateIfLive(ctx, q, listing)
	})
	if err != nil {
		return err
	}

	// The row is gone, which is what the host asked for. Bytes left behind are
	// rubbish, not a correctness problem, so a storage failure here is logged
	// rather than reported as a failed delete.
	if err := s.store.Delete(ctx, key); err != nil {
		httpx.LoggerFrom(ctx).Error("deleting photo bytes failed",
			slog.String("error", err.Error()), slog.String("key", key))
	}
	return nil
}

// renumberPhotos rewrites a listing's photo positions as 0..n-1 and makes the
// first one the cover. The covers are cleared first because the partial unique
// index would refuse two of them mid-way through.
func renumberPhotos(ctx context.Context, q *sqlc.Queries, listingID int64) error {
	remaining, err := q.ListPhotosForListing(ctx, listingID)
	if err != nil {
		return fmt.Errorf("list photos: %w", err)
	}
	if err := q.ClearPhotoCovers(ctx, listingID); err != nil {
		return fmt.Errorf("clear covers: %w", err)
	}
	for position, p := range remaining {
		if _, err := q.SetPhotoPosition(ctx, sqlc.SetPhotoPositionParams{
			ID:        p.ID,
			ListingID: listingID,
			SortOrder: int16(position),
			IsCover:   position == 0,
		}); err != nil {
			return fmt.Errorf("set photo position: %w", err)
		}
	}
	return nil
}

// OpenPhoto returns a photo's bytes if the viewer may see them.
//
// A published listing's photos are public - in phase 3 a guest with no account
// will load them. A draft's are not: privacy rests on this check, not on the
// key being hard to guess.
func (s *Service) OpenPhoto(ctx context.Context, key string, viewerID *int64) (io.ReadCloser, string, error) {
	photo, err := s.q.GetPhotoByKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", ErrNotFound
		}
		return nil, "", fmt.Errorf("get photo: %w", err)
	}

	if photo.Status != "published" {
		if viewerID == nil || *viewerID != photo.HostID {
			return nil, "", ErrNotFound
		}
	}

	body, contentType, err := s.store.Open(ctx, key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, "", ErrNotFound
		}
		return nil, "", fmt.Errorf("open photo: %w", err)
	}
	return body, contentType, nil
}

// PhotoURL is the path the browser loads a photo from. It is relative on
// purpose: an absolute URL would bake the host name and the storage backend
// into every row.
func PhotoURL(key string) string { return "/api/v1/photos/" + key }

// photoKey names an object: the listing it belongs to, then random bytes.
func photoKey(listingID int64, ext string) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate photo key: %w", err)
	}
	return fmt.Sprintf("listings/%d/%s.%s", listingID, hex.EncodeToString(raw), ext), nil
}

// CoverPhotos returns the cover photo URL of each of the given listings, for
// the host's list of places. Listings with no photos are simply absent.
//
// The ids come from the caller's own listings, which is where the ownership
// check lives: this is one query for the whole page rather than one per row.
func (s *Service) CoverPhotos(ctx context.Context, listingIDs []int64) (map[int64]string, error) {
	if len(listingIDs) == 0 {
		return map[int64]string{}, nil
	}

	rows, err := s.q.ListCoverPhotos(ctx, listingIDs)
	if err != nil {
		return nil, fmt.Errorf("list cover photos: %w", err)
	}

	covers := make(map[int64]string, len(rows))
	for _, row := range rows {
		covers[row.ListingID] = row.Url
	}
	return covers, nil
}
