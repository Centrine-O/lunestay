package listings_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/listings"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

// pngBytes returns something that sniffs as a PNG: the magic number, then
// filler. The service reads the bytes, not the file name.
func pngBytes(size int64) []byte {
	out := make([]byte, size)
	copy(out, []byte("\x89PNG\r\n\x1a\n"))
	return out
}

func jpegBytes(size int64) []byte {
	out := make([]byte, size)
	copy(out, []byte("\xff\xd8\xff\xe0"))
	return out
}

// upload adds one photo through the service.
func upload(t *testing.T, svc *listings.Service, listingID, hostID int64, name string, content []byte) int64 {
	t.Helper()
	photo, err := svc.AddPhoto(context.Background(), listingID, hostID, name,
		int64(len(content)), bytes.NewReader(content))
	if err != nil {
		t.Fatalf("AddPhoto(%s): %v", name, err)
	}
	return photo.ID
}

// Review Focus 4: the file name is a claim, the bytes are the evidence. An
// HTML file called evil.jpg is still an HTML file.
func TestAddPhotoRejectsNonImage(t *testing.T) {
	ctx := context.Background()
	svc, pool, store := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-html@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	content := []byte("<!DOCTYPE html><html><body>not a photo</body></html>")
	_, err := svc.AddPhoto(ctx, draft.ID, hostID, "evil.jpg", int64(len(content)),
		bytes.NewReader(content))
	if !errors.Is(err, listings.ErrUnsupportedMedia) {
		t.Fatalf("err = %v, want ErrUnsupportedMedia", err)
	}

	assertNothingStored(t, svc, store, ctx, draft.ID, hostID)
}

// Review Focus 4: an oversized upload is refused without being written. The
// limit is enforced on the bytes read, not on a Content-Length a client chose.
func TestAddPhotoRejectsOversized(t *testing.T) {
	ctx := context.Background()
	svc, pool, store := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-big@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	content := pngBytes(listings.MaxPhotoBytes + 1)
	// The declared size is a lie: it says the file is small.
	_, err := svc.AddPhoto(ctx, draft.ID, hostID, "huge.png", 10,
		bytes.NewReader(content))
	if !errors.Is(err, listings.ErrFileTooLarge) {
		t.Fatalf("err = %v, want ErrFileTooLarge", err)
	}

	assertNothingStored(t, svc, store, ctx, draft.ID, hostID)
}

// assertNothingStored checks a refused upload left no row and no bytes.
func assertNothingStored(t *testing.T, svc *listings.Service, store *storage.Filesystem,
	ctx context.Context, listingID, hostID int64) {
	t.Helper()

	photos, err := svc.Photos(ctx, listingID, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	if len(photos) != 0 {
		t.Fatalf("a refused upload left %d photo rows", len(photos))
	}

	// Review Focus 4 asks that nothing reach storage either. A row count
	// cannot see an orphaned file, so walk the root and look.
	var files []string
	err = filepath.WalkDir(store.Root(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk storage root: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("a refused upload wrote %v", files)
	}
}

func TestAddPhotoRejectsTwentyFirst(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-many@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	for i := 0; i < listings.MaxPhotosPerListing; i++ {
		upload(t, svc, draft.ID, hostID, fmt.Sprintf("p%d.png", i), pngBytes(64))
	}

	_, err := svc.AddPhoto(ctx, draft.ID, hostID, "one-too-many.png", 64,
		bytes.NewReader(pngBytes(64)))
	if !errors.Is(err, listings.ErrTooManyPhotos) {
		t.Fatalf("err = %v, want ErrTooManyPhotos", err)
	}
}

// The first photo a host adds is the one guests see first, without their
// having to choose. The partial unique index means there can only ever be one.
func TestFirstPhotoBecomesCover(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-cover@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	upload(t, svc, draft.ID, hostID, "first.png", pngBytes(64))
	upload(t, svc, draft.ID, hostID, "second.jpg", jpegBytes(64))

	photos, err := svc.Photos(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	if len(photos) != 2 {
		t.Fatalf("got %d photos, want 2", len(photos))
	}
	if !photos[0].IsCover {
		t.Error("the first photo should be the cover")
	}
	if photos[1].IsCover {
		t.Error("the second photo should not be the cover")
	}
}

func TestReorderRewritesSortOrderAndCover(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-reorder@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	first := upload(t, svc, draft.ID, hostID, "a.png", pngBytes(64))
	second := upload(t, svc, draft.ID, hostID, "b.png", pngBytes(64))
	third := upload(t, svc, draft.ID, hostID, "c.png", pngBytes(64))

	if err := svc.ReorderPhotos(ctx, draft.ID, hostID, []int64{third, first, second}); err != nil {
		t.Fatalf("ReorderPhotos: %v", err)
	}

	photos, err := svc.Photos(ctx, draft.ID, hostID)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	want := []int64{third, first, second}
	for i, p := range photos {
		if p.ID != want[i] {
			t.Errorf("position %d holds photo %d, want %d", i, p.ID, want[i])
		}
		if p.SortOrder != int16(i) {
			t.Errorf("photo %d has sort_order %d, want %d", p.ID, p.SortOrder, i)
		}
		if p.IsCover != (i == 0) {
			t.Errorf("photo %d IsCover = %v at position %d", p.ID, p.IsCover, i)
		}
	}
}

// Reordering takes a list of ids. One that belongs to someone else's listing
// must not be adopted into this one.
func TestReorderRejectsForeignPhotoID(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	a := host(t, pool, "reorder-a@x.com")
	b := host(t, pool, "reorder-b@x.com")

	mine, _ := svc.CreateDraft(ctx, a)
	theirs, _ := svc.CreateDraft(ctx, b)

	minePhoto := upload(t, svc, mine.ID, a, "mine.png", pngBytes(64))
	theirPhoto := upload(t, svc, theirs.ID, b, "theirs.png", pngBytes(64))

	err := svc.ReorderPhotos(ctx, mine.ID, a, []int64{theirPhoto, minePhoto})
	if err == nil {
		t.Fatal("reordering accepted a photo from another listing")
	}

	// And nothing moved.
	theirPhotos, err := svc.Photos(ctx, theirs.ID, b)
	if err != nil {
		t.Fatalf("Photos: %v", err)
	}
	if len(theirPhotos) != 1 || theirPhotos[0].ID != theirPhoto {
		t.Errorf("the other listing's photo was disturbed: %v", theirPhotos)
	}
}

func TestDeletePhotoRemovesRowAndBytes(t *testing.T) {
	ctx := context.Background()
	svc, pool, store := newServiceWithStorage(t)
	hostID := host(t, pool, "photo-delete@x.com")
	draft, _ := svc.CreateDraft(ctx, hostID)

	id := upload(t, svc, draft.ID, hostID, "gone.png", pngBytes(64))
	photos, _ := svc.Photos(ctx, draft.ID, hostID)
	key := photos[0].Key

	if err := svc.DeletePhoto(ctx, draft.ID, hostID, id); err != nil {
		t.Fatalf("DeletePhoto: %v", err)
	}

	left, _ := svc.Photos(ctx, draft.ID, hostID)
	if len(left) != 0 {
		t.Errorf("got %d photos, want none", len(left))
	}
	if _, _, err := store.Open(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("the bytes are still in storage: %v", err)
	}
}

// A draft is private. Its photos are too, or an unguessable URL would be the
// only thing between a half-written listing and the world.
func TestOpenPhotoOfDraftRefusesStranger(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	a := host(t, pool, "open-owner@x.com")
	b := host(t, pool, "open-stranger@x.com")

	draft, _ := svc.CreateDraft(ctx, a)
	upload(t, svc, draft.ID, a, "private.png", pngBytes(64))
	photos, _ := svc.Photos(ctx, draft.ID, a)
	key := photos[0].Key

	if _, _, err := svc.OpenPhoto(ctx, key, nil); !errors.Is(err, listings.ErrNotFound) {
		t.Errorf("anonymous: err = %v, want ErrNotFound", err)
	}
	if _, _, err := svc.OpenPhoto(ctx, key, &b); !errors.Is(err, listings.ErrNotFound) {
		t.Errorf("stranger: err = %v, want ErrNotFound", err)
	}

	body, contentType, err := svc.OpenPhoto(ctx, key, &a)
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	defer body.Close()
	if contentType != "image/png" {
		t.Errorf("contentType = %q, want image/png", contentType)
	}
	if got, _ := io.ReadAll(body); len(got) == 0 {
		t.Error("the owner got no bytes")
	}
}

// Once published, the photos are what a guest browsing in phase 3 will see.
func TestOpenPhotoOfPublishedIsPublic(t *testing.T) {
	ctx := context.Background()
	svc, pool, _ := newServiceWithStorage(t)
	hostID := host(t, pool, "open-public@x.com")

	draft, _ := svc.CreateDraft(ctx, hostID)
	fill(t, svc, draft.ID, hostID)
	upload(t, svc, draft.ID, hostID, "public.png", pngBytes(64))
	if _, err := svc.Publish(ctx, draft.ID, hostID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	photos, _ := svc.Photos(ctx, draft.ID, hostID)
	body, _, err := svc.OpenPhoto(ctx, photos[0].Key, nil)
	if err != nil {
		t.Fatalf("anonymous open of a published listing's photo: %v", err)
	}
	body.Close()
}

func TestOpenPhotoOfUnknownKeyIsNotFound(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newServiceWithStorage(t)

	if _, _, err := svc.OpenPhoto(ctx, "listings/1/nothing.png", nil); !errors.Is(err, listings.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// --- over HTTP -------------------------------------------------------------

func TestUploadPhotoOverHTTP(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "http-photo@x.com")
	id := createListing(t, c)

	resp := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id), "file", "room.png", pngBytes(64))
	if resp.Status != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", resp.Status, resp.Raw)
	}
	url, _ := resp.Body["url"].(string)
	if !strings.HasPrefix(url, "/api/v1/photos/") {
		t.Errorf("url = %q, want a relative API path", url)
	}
	if resp.Body["is_cover"] != true {
		t.Errorf("is_cover = %v, want true for the first photo", resp.Body["is_cover"])
	}
}

// Review Focus 4, over HTTP.
func TestUploadNonImageOverHTTPIs415(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "http-photo-html@x.com")
	id := createListing(t, c)

	resp := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id), "file", "evil.jpg",
		[]byte("<!DOCTYPE html><html></html>"))
	if resp.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "unsupported_media_type" {
		t.Errorf("code = %q, want unsupported_media_type", resp.ErrCode())
	}
}

func TestUploadOversizedOverHTTPIs413(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "http-photo-big@x.com")
	id := createListing(t, c)

	resp := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id), "file", "huge.png",
		pngBytes(listings.MaxPhotoBytes+1))
	if resp.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "file_too_large" {
		t.Errorf("code = %q, want file_too_large", resp.ErrCode())
	}
}

func TestUploadToAnotherHostsListingIs404(t *testing.T) {
	api := apitest.New(t)
	owner := hostClient(t, api, "http-photo-owner@x.com")
	stranger := hostClient(t, api, "http-photo-stranger@x.com")
	id := createListing(t, owner)

	resp := stranger.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id), "file",
		"mine.png", pngBytes(64))
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", resp.Status, resp.Raw)
	}
}

// The serving route sits outside the host guard, because in phase 3 a guest
// with no account at all will load these.
func TestServePhotoOverHTTP(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "http-photo-serve@x.com")
	id := createListing(t, c)

	created := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id), "file",
		"room.png", pngBytes(64))
	url, _ := created.Body["url"].(string)

	// The owner can see their own draft's photo.
	resp := c.Get(url)
	if resp.Status != http.StatusOK {
		t.Fatalf("owner GET %s: status %d", url, resp.Status)
	}
	if ct := resp.Headers.Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}

	// A stranger cannot, while it is still a draft.
	anon := api.NewClient()
	if got := anon.Get(url); got.Status != http.StatusNotFound {
		t.Errorf("anonymous GET %s: status %d, want 404", url, got.Status)
	}
}
