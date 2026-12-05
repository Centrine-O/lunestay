package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// Handlers serves the admin endpoints.
type Handlers struct {
	svc *Service
}

// NewHandlers builds the handler set.
func NewHandlers(svc *Service) *Handlers { return &Handlers{svc: svc} }

// userSummary is what an admin sees when looking an account up. It carries
// the moderation fields a public profile must never show.
type userSummary struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	IsHost        bool      `json:"is_host"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
}

// Routes mounts the admin endpoints. The caller supplies the admin guard.
func (h *Handlers) Routes(r chi.Router, requireAdmin func(http.Handler) http.Handler) {
	r.Route("/admin", func(r chi.Router) {
		r.Use(requireAdmin)
		r.Get("/users", h.lookup)
		r.Post("/users/{id}/suspend", h.suspend)
		r.Post("/users/{id}/unsuspend", h.unsuspend)
	})
}

func (h *Handlers) lookup(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	if email == "" {
		httpx.WriteError(w, r, httpx.ValidationError(map[string]string{
			"email": "Give an email address to look up.",
		}))
		return
	}

	user, err := h.svc.FindByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "not_found", "No such user."))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, userSummary{
		ID:            user.ID,
		Email:         user.Email,
		FirstName:     user.FirstName,
		LastName:      user.LastName,
		Role:          user.Role,
		Status:        user.Status,
		IsHost:        user.IsHost,
		EmailVerified: user.EmailVerifiedAt != nil,
		CreatedAt:     user.CreatedAt,
	})
}

func (h *Handlers) suspend(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, h.svc.Suspend, "suspended")
}

func (h *Handlers) unsuspend(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, h.svc.Unsuspend, "active")
}

func (h *Handlers) setStatus(w http.ResponseWriter, r *http.Request, action func(context.Context, int64) error, status string) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "not_found", "No such user."))
		return
	}
	if err := action(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": status})
}
