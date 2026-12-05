package listings

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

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

// Routes mounts the listing endpoints. The caller supplies the host guard, so
// this package does not decide who may host.
func (h *Handlers) Routes(r chi.Router, requireHost func(http.Handler) http.Handler) {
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
	httpx.WriteJSON(w, http.StatusOK, h.detail(r, listing))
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

	out := make([]SummaryResponse, 0, len(mine))
	for _, l := range mine {
		out = append(out, Summary(l, nil))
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
	httpx.WriteJSON(w, http.StatusOK, h.detail(r, listing))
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
	httpx.WriteJSON(w, http.StatusOK, h.detail(r, listing))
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
	httpx.WriteJSON(w, http.StatusOK, h.detail(r, listing))
}

// detail assembles the editor's view: the listing, its photos in order, and
// the amenities it has. A failure to read either is logged and reported as
// none rather than failing the whole response — the editor can still be used.
func (h *Handlers) detail(r *http.Request, listing sqlc.Listing) DetailResponse {
	photos, err := h.svc.Photos(r.Context(), listing.ID, listing.HostID)
	if err != nil {
		httpx.LoggerFrom(r.Context()).Error("loading listing photos failed",
			slog.String("error", err.Error()), slog.Int64("listing_id", listing.ID))
	}
	return Detail(listing, photos, nil)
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
