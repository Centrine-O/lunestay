package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
)

// SessionCookieName is the only cookie the browser holds. It is host-only
// (no Domain), so it is never sent to a sibling subdomain.
const SessionCookieName = "lunestay_session"

const ctxKeyUser ctxKey = 100

// CurrentUser is the slice of a user that authorisation decisions need.
type CurrentUser struct {
	ID            int64
	Role          string
	Status        string
	EmailVerified bool
	IsHost        bool
}

// IsAdmin reports whether the user may use the admin endpoints.
func (u CurrentUser) IsAdmin() bool { return u.Role == "admin" }

// UserLoader fetches the current user for a session's id.
type UserLoader func(ctx context.Context, id int64) (CurrentUser, error)

// UserFrom returns the authenticated user, if there is one.
func UserFrom(ctx context.Context) (CurrentUser, bool) {
	user, ok := ctx.Value(ctxKeyUser).(CurrentUser)
	return user, ok
}

// LoadSession attaches the current user when the cookie names a live session
// AND the account is still active. It never rejects a request itself —
// anonymous access is normal — so the guards below do the refusing.
//
// The status is read from the database on every request rather than cached in
// the session, which is what makes suspension immediate: an attacker holding
// a stolen cookie loses access the moment an admin acts.
func LoadSession(store *session.Store, load UserLoader, secure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				next.ServeHTTP(w, r)
				return
			}

			userID, refreshed, err := store.Lookup(r.Context(), cookie.Value)
			if err != nil {
				if !errors.Is(err, session.ErrNotFound) {
					LoggerFrom(r.Context()).Error("session lookup failed", slog.String("error", err.Error()))
				}
				next.ServeHTTP(w, r)
				return
			}

			user, err := load(r.Context(), userID)
			if err != nil {
				LoggerFrom(r.Context()).Error("loading session user failed", slog.String("error", err.Error()))
				next.ServeHTTP(w, r)
				return
			}
			if user.Status != "active" {
				next.ServeHTTP(w, r)
				return
			}

			// The server just slid this session's expiry; slide the
			// browser's copy too, or a cookie issued 30 days ago expires
			// under someone who has been using the site every day.
			if refreshed {
				SetSessionCookie(w, cookie.Value, secure)
			}

			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyUser, user)))
		})
	}
}

// RequireUser rejects anonymous requests.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			WriteError(w, r, Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireVerified rejects users who have not proven their email address.
func RequireVerified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFrom(r.Context())
		if !ok {
			WriteError(w, r, Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
			return
		}
		if !user.EmailVerified {
			WriteError(w, r, Errorf(http.StatusForbidden, "email_not_verified",
				"Please verify your email address first."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin rejects everyone but admins.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFrom(r.Context())
		if !ok {
			WriteError(w, r, Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
			return
		}
		if !user.IsAdmin() {
			WriteError(w, r, Errorf(http.StatusForbidden, "forbidden", "You do not have access to this."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireHost rejects everyone who cannot own a listing.
//
// Verification is checked before the host flag on purpose. Becoming a host
// already demands a verified email, so an unverified host is someone whose
// address stopped being verified - telling them "become a host first" would
// send them to a button they have already pressed.
func RequireHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFrom(r.Context())
		if !ok {
			WriteError(w, r, Errorf(http.StatusUnauthorized, "unauthenticated", "Please log in."))
			return
		}
		if !user.EmailVerified {
			WriteError(w, r, Errorf(http.StatusForbidden, "email_not_verified",
				"Please verify your email address first."))
			return
		}
		if !user.IsHost {
			WriteError(w, r, Errorf(http.StatusForbidden, "not_a_host",
				"You need to become a host first."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SetSessionCookie writes the login cookie. secure is on in production only,
// so development over plain http still works.
func SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(session.TTL.Seconds()),
	})
}

// ClearSessionCookie deletes the login cookie.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
