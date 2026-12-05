package httpx

import (
	"net/http"
	"net/url"
	"strings"
)

// RequireSameOrigin rejects state-changing requests that did not come from
// the app's own origin. Together with SameSite=Lax cookies this is the CSRF
// defence: a cross-site form POST carries either a foreign Origin or none at
// all, and both are refused.
//
// Safe methods pass untouched — they change nothing, and blocking them would
// break ordinary navigation.
func RequireSameOrigin(appBaseURL string) func(http.Handler) http.Handler {
	want := strings.TrimRight(appBaseURL, "/")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}

			if origin := r.Header.Get("Origin"); origin != "" {
				if strings.TrimRight(origin, "/") != want {
					rejectOrigin(w, r)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			// No Origin: some older clients send only Referer. Compare the
			// parsed origin, never a string prefix — "http://localhost:3000"
			// is a prefix of "http://localhost:3000.evil.example".
			if referer := r.Header.Get("Referer"); referer != "" && sameOrigin(referer, want) {
				next.ServeHTTP(w, r)
				return
			}

			rejectOrigin(w, r)
		})
	}
}

// sameOrigin reports whether rawURL's scheme, host and port match want.
func sameOrigin(rawURL, want string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	return u.Scheme+"://"+u.Host == want
}

func rejectOrigin(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, Errorf(http.StatusForbidden, "bad_origin",
		"This request did not come from the Lunestay site."))
}
