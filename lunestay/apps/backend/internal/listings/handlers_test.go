package listings_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil/apitest"
)

// hostClient signs someone up, verifies them and makes them a host.
func hostClient(t *testing.T, api *apitest.API, email string) *apitest.Client {
	t.Helper()
	c := api.SignupAndVerify(email)
	if resp := c.Post("/api/v1/me/become-host", nil); resp.Status != http.StatusOK {
		t.Fatalf("become-host %s: status %d body %s", email, resp.Status, resp.Raw)
	}
	return c
}

// createListing creates a draft and returns its id.
func createListing(t *testing.T, c *apitest.Client) int64 {
	t.Helper()
	resp := c.Post("/api/v1/listings", nil)
	if resp.Status != http.StatusCreated {
		t.Fatalf("create listing: status %d body %s", resp.Status, resp.Raw)
	}
	id, ok := resp.Body["id"].(float64)
	if !ok {
		t.Fatalf("response has no id: %s", resp.Raw)
	}
	return int64(id)
}

// Listing a place is a deliberate step, taken on the account page. Posting to
// /listings does not quietly make someone a host.
func TestCreateListingRequiresHost(t *testing.T) {
	api := apitest.New(t)
	guest := api.SignupAndVerify("guest@x.com")

	resp := guest.Post("/api/v1/listings", nil)
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "not_a_host" {
		t.Errorf("code = %q, want not_a_host", resp.ErrCode())
	}
}

func TestCreateListingReturnsDraft(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "creator@x.com")

	resp := c.Post("/api/v1/listings", nil)
	if resp.Status != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", resp.Status, resp.Raw)
	}
	if got := resp.Body["status"]; got != "draft" {
		t.Errorf("status field = %v, want draft", got)
	}
	if _, ok := resp.Body["id"].(float64); !ok {
		t.Errorf("response has no id: %s", resp.Raw)
	}
	if got := resp.Body["currency"]; got != "KES" {
		t.Errorf("currency = %v, want KES", got)
	}
	// An untouched draft has nothing in it, and the editor needs to tell
	// "not answered" from "answered as empty".
	if got, ok := resp.Body["title"]; !ok || got != nil {
		t.Errorf("title = %v, want an explicit null", got)
	}
	photos, ok := resp.Body["photos"].([]any)
	if !ok || len(photos) != 0 {
		t.Errorf("photos = %v, want an empty list rather than null", resp.Body["photos"])
	}
}

// Review Focus 1: a stranger gets the same answer as someone asking for a
// listing that was never there. 403 would confirm it exists.
func TestGetListingOfAnotherHostIs404(t *testing.T) {
	api := apitest.New(t)
	owner := hostClient(t, api, "get-owner@x.com")
	stranger := hostClient(t, api, "get-stranger@x.com")
	id := createListing(t, owner)

	resp := stranger.Get(fmt.Sprintf("/api/v1/listings/%d", id))
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "not_found" {
		t.Errorf("code = %q, want not_found", resp.ErrCode())
	}

	missing := stranger.Get("/api/v1/listings/999999")
	if missing.Status != resp.Status || missing.ErrCode() != resp.ErrCode() {
		t.Errorf("a listing that exists and one that does not must answer alike: %s vs %s",
			resp.Raw, missing.Raw)
	}
}

func TestPatchListingOfAnotherHostIs404(t *testing.T) {
	api := apitest.New(t)
	owner := hostClient(t, api, "patch-h-owner@x.com")
	stranger := hostClient(t, api, "patch-h-stranger@x.com")
	id := createListing(t, owner)

	resp := stranger.Patch(fmt.Sprintf("/api/v1/listings/%d", id),
		map[string]any{"title": "Mine now"})
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrCode() != "not_found" {
		t.Errorf("code = %q, want not_found", resp.ErrCode())
	}

	// And nothing changed.
	after := owner.Get(fmt.Sprintf("/api/v1/listings/%d", id))
	if after.Body["title"] != nil {
		t.Errorf("title = %v, want it untouched", after.Body["title"])
	}
}

func TestDeleteListingOfAnotherHostIs404(t *testing.T) {
	api := apitest.New(t)
	owner := hostClient(t, api, "del-h-owner@x.com")
	stranger := hostClient(t, api, "del-h-stranger@x.com")
	id := createListing(t, owner)

	resp := stranger.Delete(fmt.Sprintf("/api/v1/listings/%d", id))
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", resp.Status, resp.Raw)
	}
	if owner.Get(fmt.Sprintf("/api/v1/listings/%d", id)).Status != http.StatusOK {
		t.Error("the listing should still be there")
	}
}

func TestDeleteOwnDraft(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "del-own@x.com")
	id := createListing(t, c)

	if resp := c.Delete(fmt.Sprintf("/api/v1/listings/%d", id)); resp.Status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %s", resp.Status, resp.Raw)
	}
	if c.Get(fmt.Sprintf("/api/v1/listings/%d", id)).Status != http.StatusNotFound {
		t.Error("the draft should be gone")
	}
}

func TestListListingsReturnsOnlyMine(t *testing.T) {
	api := apitest.New(t)
	a := hostClient(t, api, "mine-a@x.com")
	b := hostClient(t, api, "mine-b@x.com")

	createListing(t, a)
	createListing(t, a)
	createListing(t, b)

	resp := a.Get("/api/v1/listings")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	items, ok := resp.Body["listings"].([]any)
	if !ok {
		t.Fatalf("body has no listings array: %s", resp.Raw)
	}
	if len(items) != 2 {
		t.Fatalf("got %d listings, want 2: %s", len(items), resp.Raw)
	}
}

func TestPatchUpdatesOwnListing(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "patch-own@x.com")
	id := createListing(t, c)

	resp := c.Patch(fmt.Sprintf("/api/v1/listings/%d", id), map[string]any{
		"title":                 "Quiet garden cottage in Karen",
		"price_per_night_cents": 450000,
	})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	if resp.Body["title"] != "Quiet garden cottage in Karen" {
		t.Errorf("title = %v", resp.Body["title"])
	}
	if resp.Body["price_per_night_cents"] != float64(450000) {
		t.Errorf("price = %v, want 450000 cents", resp.Body["price_per_night_cents"])
	}
}

func TestPatchReportsBadFields(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "patch-bad@x.com")
	id := createListing(t, c)

	resp := c.Patch(fmt.Sprintf("/api/v1/listings/%d", id),
		map[string]any{"price_per_night_cents": 0})
	if resp.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body %s", resp.Status, resp.Raw)
	}
	if resp.ErrField("price_per_night_cents") == "" {
		t.Errorf("want a message on price_per_night_cents; got %s", resp.Raw)
	}
}

// The host's list of places shows each one's cover photo. Without it every
// row on that page is a grey rectangle.
func TestListListingsIncludesCoverPhoto(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "list-cover@x.com")
	withPhoto := createListing(t, c)
	withoutPhoto := createListing(t, c)

	upload := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", withPhoto),
		"file", "room.png", pngBytes(64))
	if upload.Status != http.StatusCreated {
		t.Fatalf("upload: status %d body %s", upload.Status, upload.Raw)
	}
	coverURL, _ := upload.Body["url"].(string)
	if coverURL == "" {
		t.Fatalf("upload returned no url: %s", upload.Raw)
	}

	resp := c.Get("/api/v1/listings")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", resp.Status, resp.Raw)
	}
	items, _ := resp.Body["listings"].([]any)

	found := map[int64]any{}
	for _, item := range items {
		row, _ := item.(map[string]any)
		id, _ := row["id"].(float64)
		found[int64(id)] = row["cover_photo_url"]
	}

	if got := found[withPhoto]; got != coverURL {
		t.Errorf("cover_photo_url = %v, want %q", got, coverURL)
	}
	// A listing with no photos says so with a null, not with someone else's.
	if got := found[withoutPhoto]; got != nil {
		t.Errorf("cover_photo_url = %v, want null for a listing with no photos", got)
	}
}

// breakTable makes every read of one table fail, and puts it back afterwards.
// It is how a test reaches the path where a query returns an error, without
// taking the whole pool down and losing the session with it.
func breakTable(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "ALTER TABLE "+name+" RENAME TO "+name+"_hidden"); err != nil {
		t.Fatalf("hide %s: %v", name, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+name+"_hidden RENAME TO "+name); err != nil {
			t.Fatalf("restore %s: %v", name, err)
		}
	})
}

// A listing that cannot be read is not a listing with nothing in it. Saying
// "no photos" to a host whose photos are simply unreadable invites them to
// upload the whole set again - and tells the editor the listing is no longer
// publishable.
func TestDetailFailsLoudlyWhenPhotosCannotBeRead(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "detail-photos-unreadable@x.com")
	id := createListing(t, c)

	upload := c.PostFile(fmt.Sprintf("/api/v1/listings/%d/photos", id),
		"file", "room.png", pngBytes(64))
	if upload.Status != http.StatusCreated {
		t.Fatalf("upload: status %d body %s", upload.Status, upload.Raw)
	}

	breakTable(t, api.Pool, "listing_photos")

	resp := c.Get(fmt.Sprintf("/api/v1/listings/%d", id))
	if resp.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body %s", resp.Status, resp.Raw)
	}
}

func TestDetailFailsLoudlyWhenAmenitiesCannotBeRead(t *testing.T) {
	api := apitest.New(t)
	c := hostClient(t, api, "detail-amenities-unreadable@x.com")
	id := createListing(t, c)

	breakTable(t, api.Pool, "listing_amenities")

	resp := c.Get(fmt.Sprintf("/api/v1/listings/%d", id))
	if resp.Status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body %s", resp.Status, resp.Raw)
	}
}
