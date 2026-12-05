package users

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

// Field limits, matching the column widths in migration 001.
const (
	maxNameLength = 100
	maxBioLength  = 1000
)

// phonePattern is deliberately loose: Kenyan numbers are entered in several
// shapes, and the number is proven by SMS at first booking, not here.
var phonePattern = regexp.MustCompile(`^\+?[0-9 ]{7,20}$`)

// Handlers serves the profile endpoints.
type Handlers struct {
	q *sqlc.Queries
}

// NewHandlers builds the handler set.
func NewHandlers(q *sqlc.Queries) *Handlers { return &Handlers{q: q} }

// Routes mounts the profile endpoints. The caller supplies the guards.
func (h *Handlers) Routes(r chi.Router, requireUser, requireVerified func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/me", h.me)
		r.Patch("/me", h.patchMe)
		r.With(requireVerified).Post("/me/become-host", h.becomeHost)
	})

	r.Get("/users/{id}", h.publicProfile)
}

func (h *Handlers) me(w http.ResponseWriter, r *http.Request) {
	user, err := h.currentUser(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Me(user))
}

// patchInput uses pointers so an absent field and an empty one are different
// things: a partial patch must not blank what it does not mention.
type patchInput struct {
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Bio       *string `json:"bio"`
	Phone     *string `json:"phone"`
}

func (h *Handlers) patchMe(w http.ResponseWriter, r *http.Request) {
	var in patchInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	user, err := h.currentUser(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	fields := map[string]string{}

	firstName := user.FirstName
	if in.FirstName != nil {
		firstName = strings.TrimSpace(*in.FirstName)
		if msg := validateName(firstName); msg != "" {
			fields["first_name"] = msg
		}
	}

	lastName := user.LastName
	if in.LastName != nil {
		lastName = strings.TrimSpace(*in.LastName)
		if msg := validateName(lastName); msg != "" {
			fields["last_name"] = msg
		}
	}

	// Empty string means "clear it"; the query turns that into NULL.
	bio := deref(user.Bio)
	if in.Bio != nil {
		bio = strings.TrimSpace(*in.Bio)
		if utf8.RuneCountInString(bio) > maxBioLength {
			fields["bio"] = "Please keep your bio under 1000 characters."
		}
	}

	phone := deref(user.Phone)
	if in.Phone != nil {
		phone = strings.TrimSpace(*in.Phone)
		if phone != "" && !phonePattern.MatchString(phone) {
			fields["phone"] = "That doesn't look like a phone number."
		}
	}

	if len(fields) > 0 {
		httpx.WriteError(w, r, httpx.ValidationError(fields))
		return
	}

	updated, err := h.q.UpdateProfile(r.Context(), sqlc.UpdateProfileParams{
		ID:        user.ID,
		FirstName: firstName,
		LastName:  lastName,
		Bio:       bio,
		Phone:     phone,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Me(updated))
}

func (h *Handlers) becomeHost(w http.ResponseWriter, r *http.Request) {
	user, err := h.currentUser(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	// Idempotent: a second click is not an error.
	if !user.IsHost {
		if err := h.q.SetHost(r.Context(), user.ID); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		user, err = h.q.GetUserByID(r.Context(), user.ID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, Me(user))
}

func (h *Handlers) publicProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		notFound(w, r)
		return
	}

	user, err := h.q.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			notFound(w, r)
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	// A suspended account is invisible, and indistinguishable from one that
	// never existed.
	if user.Status != "active" {
		notFound(w, r)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, Public(user))
}

// currentUser loads the full row for the authenticated user.
func (h *Handlers) currentUser(r *http.Request) (sqlc.User, error) {
	current, ok := httpx.UserFrom(r.Context())
	if !ok {
		return sqlc.User{}, httpx.Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in.")
	}
	return h.q.GetUserByID(r.Context(), current.ID)
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "not_found", "No such user."))
}

func validateName(name string) string {
	if name == "" {
		return "This field is required."
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return "Please keep this under 100 characters."
	}
	return ""
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
