package auth

import (
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/users"
)

// Rate limits, per the design's "real money" standard: enough headroom for a
// forgetful person, not enough for a password-spraying script.
const (
	loginLimit        = 10
	loginWindow       = 15 * time.Minute
	signupLimit       = 5
	signupWindow      = time.Hour
	emailActionLimit  = 3
	emailActionWindow = time.Hour
)

// Handlers serves the auth endpoints.
type Handlers struct {
	svc      *Service
	limiter  *httpx.RateLimiter
	trusted  []netip.Prefix
	secure   bool
	provider GoogleProvider
}

// NewHandlers builds the handler set. provider may be nil, which is how
// Google sign-in is left off in development.
func NewHandlers(svc *Service, limiter *httpx.RateLimiter, trusted []netip.Prefix, secure bool, provider GoogleProvider) *Handlers {
	return &Handlers{svc: svc, limiter: limiter, trusted: trusted, secure: secure, provider: provider}
}

// Routes mounts the auth endpoints under /auth.
func (h *Handlers) Routes(r chi.Router) {
	r.Post("/signup", h.signup)
	r.Post("/login", h.login)
	r.Post("/verify-email", h.verifyEmail)
	r.Post("/forgot-password", h.forgotPassword)
	r.Post("/reset-password", h.resetPassword)
	r.Get("/providers", h.providers)
	r.Get("/google/start", h.googleStart)
	// A GET, so the origin guard does not apply — Google redirects the
	// browser here and cannot send our Origin header.
	r.Get("/google/callback", h.googleCallback)

	r.Group(func(r chi.Router) {
		r.Use(httpx.RequireUser)
		r.Post("/logout", h.logout)
		r.Post("/resend-verification", h.resendVerification)
	})
}

func (h *Handlers) signup(w http.ResponseWriter, r *http.Request) {
	var in SignupInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	ip := httpx.ClientIP(r, h.trusted)
	if !h.allow(w, r, "signup:"+ip.String(), signupLimit, signupWindow) {
		return
	}

	if err := h.svc.Signup(r.Context(), in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "check_email"})
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	// Keyed by IP and email together: one attacker cannot lock out every
	// account from one address, and one account cannot be locked out from
	// every address.
	ip := httpx.ClientIP(r, h.trusted)
	key := "login:" + ip.String() + ":" + NormalizeEmail(in.Email)
	if !h.allow(w, r, key, loginLimit, loginWindow) {
		return
	}

	user, token, err := h.svc.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.SetSessionCookie(w, token, h.secure)
	httpx.WriteJSON(w, http.StatusOK, users.Me(user))
}

func (h *Handlers) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	user, token, err := h.svc.VerifyEmail(r.Context(), in.Token)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.SetSessionCookie(w, token, h.secure)
	httpx.WriteJSON(w, http.StatusOK, users.Me(user))
}

func (h *Handlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if !h.allow(w, r, "forgot:"+NormalizeEmail(in.Email), emailActionLimit, emailActionWindow) {
		return
	}

	if err := h.svc.ForgotPassword(r.Context(), in.Email); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	// The same answer whether or not the address has an account.
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "check_email"})
}

func (h *Handlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(httpx.SessionCookieName); err == nil {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	httpx.ClearSessionCookie(w, h.secure)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) resendVerification(w http.ResponseWriter, r *http.Request) {
	user, ok := httpx.UserFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
		return
	}

	// Already-verified accounts never send mail, so they are not limited.
	if !user.EmailVerified {
		full, err := h.svc.q.GetUserByID(r.Context(), user.ID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !h.allow(w, r, "resend:"+full.Email, emailActionLimit, emailActionWindow) {
			return
		}
	}

	if err := h.svc.ResendVerification(r.Context(), user.ID); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) providers(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"google": h.provider != nil})
}

// Me writes the current user. It lives here so Task 7's flows are complete;
// the users package owns the richer profile endpoints.
func (h *Handlers) Me(w http.ResponseWriter, r *http.Request) {
	current, ok := httpx.UserFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
		return
	}
	user, err := h.svc.q.GetUserByID(r.Context(), current.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, users.Me(user))
}

// allow applies a rate limit, writing the 429 itself when it trips.
func (h *Handlers) allow(w http.ResponseWriter, r *http.Request, key string, limit int, window time.Duration) bool {
	if h.limiter == nil {
		return true
	}
	ok, retryAfter, err := h.limiter.Allow(r.Context(), key, limit, window)
	if err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	if !ok {
		httpx.TooManyRequests(w, r, retryAfter)
		return false
	}
	return true
}

// Queries exposes the service's queries to sibling packages that build on it.
func (h *Handlers) Queries() *sqlc.Queries { return h.svc.q }
