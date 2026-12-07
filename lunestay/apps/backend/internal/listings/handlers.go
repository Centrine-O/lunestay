package listings

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// Handlers serves the listing endpoints.
type Handlers struct {
	svc *Service
}

// NewHandlers builds the handler set.
func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

// Routes mounts the listing endpoints. The caller supplies the guards, so this
// package does not decide who may host.
func (h *Handlers) Routes(r chi.Router, requireUser, requireHost func(http.Handler) http.Handler) {
	// The editor loads the amenity list before anything has been saved, and
	// before the person has necessarily become a host.
	r.With(requireUser).Get("/amenities", h.listAmenities)

	r.Group(func(r chi.Router) {
		r.Use(requireHost)

		r.Post("/listings", h.create)
		r.Get("/listings", h.list)
		r.Get("/listings/{id}", h.get)
		r.Patch("/listings/{id}", h.patch)
		r.Delete("/listings/{id}", h.delete)
		r.Post("/listings/{id}/publish", h.publish)
		r.Post("/listings/{id}/unpublish", h.unpublish)

		r.Post("/listings/{id}/photos", h.addPhoto)
		r.Patch("/listings/{id}/photos/order", h.reorderPhotos)
		r.Delete("/listings/{id}/photos/{photoID}", h.deletePhoto)

		r.Put("/listings/{id}/amenities", h.setAmenities)
		r.Get("/listings/{id}/blocked-dates", h.blockedDates)
		r.Put("/listings/{id}/blocked-dates", h.setBlockedDates)
	})

	// Outside the host guard: in phase 3 a guest with no account loads these,
	// and OpenPhoto decides who may see what.
	r.Get("/photos/*", h.servePhoto)
}

func (h *Handlers) addPhoto(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	// Cap what the multipart reader will buffer; the service enforces the
	// real limit on the bytes it reads.
	r.Body = http.MaxBytesReader(w, r.Body, MaxPhotoBytes+(1<<20))

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusBadRequest, "no_file",
			"Choose a photo to upload."))
		return
	}
	defer file.Close()

	photo, err := h.svc.AddPhoto(r.Context(), id, user.ID, header.Filename, header.Size, file)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, PhotoResponse{
		ID:        photo.ID,
		URL:       photo.Url,
		Caption:   photo.Caption,
		SortOrder: photo.SortOrder,
		IsCover:   photo.IsCover,
	})
}

type reorderInput struct {
	PhotoIDs []int64 `json:"photo_ids"`
}

func (h *Handlers) reorderPhotos(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in reorderInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.ReorderPhotos(r.Context(), id, user.ID, in.PhotoIDs); err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetail(w, r, id, user.ID)
}

func (h *Handlers) deletePhoto(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	photoID, err := strconv.ParseInt(chi.URLParam(r, "photoID"), 10, 64)
	if err != nil {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "not_found", "No such photo."))
		return
	}

	if err := h.svc.DeletePhoto(r.Context(), id, user.ID, photoID); err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetail(w, r, id, user.ID)
}

// servePhoto streams a photo's bytes. The key is everything after /photos/.
func (h *Handlers) servePhoto(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "*")

	var viewer *int64
	if user, ok := httpx.UserFrom(r.Context()); ok {
		viewer = &user.ID
	}

	body, contentType, err := h.svc.OpenPhoto(r.Context(), key, viewer)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", contentType)
	// The bytes under a key never change - a new photo gets a new key - so
	// this is safe to cache hard. Private, because a draft's photos are.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(w, body); err != nil {
		httpx.LoggerFrom(r.Context()).Warn("photo stream interrupted",
			slog.String("error", err.Error()))
	}
}

// writeDetail answers with the listing as it now stands.
func (h *Handlers) writeDetail(w http.ResponseWriter, r *http.Request, id, hostID int64) {
	listing, err := h.svc.Get(r.Context(), id, hostID)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetailOf(w, r, listing)
}

func (h *Handlers) create(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())

	listing, err := h.svc.CreateDraft(r.Context(), user.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, Detail(listing, nil, nil))
}

func (h *Handlers) list(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())

	mine, err := h.svc.ListForHost(r.Context(), user.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	ids := make([]int64, 0, len(mine))
	for _, l := range mine {
		ids = append(ids, l.ID)
	}
	covers, err := h.svc.CoverPhotos(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	out := make([]SummaryResponse, 0, len(mine))
	for _, l := range mine {
		var cover *string
		if url, ok := covers[l.ID]; ok {
			cover = &url
		}
		out = append(out, Summary(l, cover))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"listings": out})
}

func (h *Handlers) get(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	listing, err := h.svc.Get(r.Context(), id, user.ID)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetailOf(w, r, listing)
}

func (h *Handlers) patch(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in PatchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	listing, err := h.svc.Patch(r.Context(), id, user.ID, in)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetailOf(w, r, listing)
}

func (h *Handlers) delete(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.DeleteDraft(r.Context(), id, user.ID); err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) publish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, h.svc.Publish)
}

func (h *Handlers) unpublish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, h.svc.Unpublish)
}

// setStatus is the shared body of publish and unpublish: same lookup, same
// ownership answer, same response shape.
func (h *Handlers) setStatus(w http.ResponseWriter, r *http.Request,
	change func(context.Context, int64, int64) (sqlc.Listing, error)) {

	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	listing, err := change(r.Context(), id, user.ID)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetailOf(w, r, listing)
}

// detail assembles the editor's view: the listing, its photos in order, and
// the amenities it has. A failure to read either is logged and reported as
// none rather than failing the whole response — the editor can still be used.
// detail assembles the listing as the host sees it.
//
// A read that fails is an error, not an empty list: answering "no photos" for
// a listing whose photos are merely unreadable tells a host to upload them all
// again, and puts "Add at least one photo" on a listing that has one.
func (h *Handlers) detail(r *http.Request, listing sqlc.Listing) (DetailResponse, error) {
	photos, err := h.svc.Photos(r.Context(), listing.ID, listing.HostID)
	if err != nil {
		return DetailResponse{}, fmt.Errorf("load photos for listing %d: %w", listing.ID, err)
	}
	amenities, err := h.svc.AmenityIDs(r.Context(), listing.ID)
	if err != nil {
		return DetailResponse{}, fmt.Errorf("load amenities for listing %d: %w", listing.ID, err)
	}
	return Detail(listing, photos, amenities), nil
}

// writeDetailOf answers with the assembled listing, or fails the request.
func (h *Handlers) writeDetailOf(w http.ResponseWriter, r *http.Request, listing sqlc.Listing) {
	body, err := h.detail(r, listing)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

// listingID reads the {id} path parameter.
func listingID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		// Not a number is not a listing, and saying so would distinguish a
		// malformed id from one that is simply not yours.
		return 0, httpx.Errorf(http.StatusNotFound, "not_found", "No such listing.")
	}
	return id, nil
}

// asIncomplete returns the publish-gate error inside err, or nil.
func asIncomplete(err error) *IncompleteError {
	var gate *IncompleteError
	if errors.As(err, &gate) {
		return gate
	}
	return nil
}

// apiError maps the service's errors onto the wire.
func apiError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return httpx.Errorf(http.StatusNotFound, "not_found", "No such listing.")
	case errors.Is(err, ErrUnsupportedMedia):
		return httpx.Errorf(http.StatusUnsupportedMediaType, "unsupported_media_type",
			"Photos must be JPEG, PNG or WebP.")
	case errors.Is(err, ErrFileTooLarge):
		return httpx.Errorf(http.StatusRequestEntityTooLarge, "file_too_large",
			"That photo is larger than 10 MB.")
	case errors.Is(err, ErrTooManyPhotos):
		return httpx.Errorf(http.StatusUnprocessableEntity, "too_many_photos",
			"A listing can have 20 photos at most.")
	case asIncomplete(err) != nil:
		gate := asIncomplete(err)
		return &httpx.Error{
			Status:  http.StatusUnprocessableEntity,
			Code:    "incomplete",
			Message: "This listing isn't ready to publish yet.",
			Fields:  gate.Missing,
		}
	case errors.Is(err, ErrNotADraft):
		return httpx.Errorf(http.StatusConflict, "not_a_draft",
			"A published listing can be unpublished, but not deleted.")
	default:
		return err
	}
}

// --- amenities and calendar ------------------------------------------------

// AmenityResponse is one amenity on the fixed list.
type AmenityResponse struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Icon     *string `json:"icon"`
}

func (h *Handlers) listAmenities(w http.ResponseWriter, r *http.Request) {
	all, err := h.svc.ListAmenities(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	out := make([]AmenityResponse, 0, len(all))
	for _, a := range all {
		out = append(out, AmenityResponse{ID: a.ID, Name: a.Name, Category: a.Category, Icon: a.Icon})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"amenities": out})
}

type amenitiesInput struct {
	AmenityIDs []int64 `json:"amenity_ids"`
}

func (h *Handlers) setAmenities(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in amenitiesInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.SetAmenities(r.Context(), id, user.ID, in.AmenityIDs); err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	h.writeDetail(w, r, id, user.ID)
}

// dateLayout is how a calendar date crosses the wire: a plain day, no time and
// no zone, because that is what a calendar is about.
const dateLayout = "2006-01-02"

type blockedDatesInput struct {
	Block   []string `json:"block"`
	Unblock []string `json:"unblock"`
}

func (h *Handlers) blockedDates(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	from, err := parseDate(r.URL.Query().Get("from"), "from")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	to, err := parseDate(r.URL.Query().Get("to"), "to")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	dates, err := h.svc.BlockedDates(r.Context(), id, user.ID, from, to)
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}

	out := make([]string, 0, len(dates))
	for _, d := range dates {
		out = append(out, d.Format(dateLayout))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"dates": out})
}

func (h *Handlers) setBlockedDates(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFrom(r.Context())
	id, err := listingID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in blockedDatesInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	block, err := parseDates(in.Block, "block")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	unblock, err := parseDates(in.Unblock, "unblock")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.SetBlockedDates(r.Context(), id, user.ID, block, unblock); err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}

	dates, err := h.svc.BlockedDates(r.Context(), id, user.ID, earliest(block, unblock), latest(block, unblock))
	if err != nil {
		httpx.WriteError(w, r, apiError(err))
		return
	}
	out := make([]string, 0, len(dates))
	for _, d := range dates {
		out = append(out, d.Format(dateLayout))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"dates": out})
}

func parseDate(raw, field string) (time.Time, error) {
	d, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, httpx.ValidationError(map[string]string{
			field: "Use a date like 2027-03-14.",
		})
	}
	return d, nil
}

func parseDates(raw []string, field string) ([]time.Time, error) {
	out := make([]time.Time, 0, len(raw))
	for _, value := range raw {
		d, err := parseDate(value, field)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// earliest and latest bound the range the response echoes back, so a client
// sees the result of its own edit without a second request.
func earliest(groups ...[]time.Time) time.Time {
	var out time.Time
	for _, group := range groups {
		for _, d := range group {
			if out.IsZero() || d.Before(out) {
				out = d
			}
		}
	}
	return out
}

func latest(groups ...[]time.Time) time.Time {
	var out time.Time
	for _, group := range groups {
		for _, d := range group {
			if d.After(out) {
				out = d
			}
		}
	}
	return out
}
