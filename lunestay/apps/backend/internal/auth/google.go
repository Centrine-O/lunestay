package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	googleoauth "golang.org/x/oauth2/google"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"unicode/utf8"
)

// GoogleIdentity is what Google tells us about a person.
type GoogleIdentity struct {
	Sub           string
	Email         string
	GivenName     string
	FamilyName    string
	Picture       string
	EmailVerified bool
}

// GoogleProvider is the OAuth dance, behind an interface so account matching
// can be tested without talking to Google.
type GoogleProvider interface {
	AuthURL(state, codeVerifier string) string
	Exchange(ctx context.Context, code, codeVerifier string) (GoogleIdentity, error)
}

// OAuthCookieName holds state, PKCE verifier and the post-login destination
// between the redirect to Google and the callback.
const OAuthCookieName = "lunestay_oauth"

// oauthCookieTTL is deliberately short: it only has to survive one sign-in.
const oauthCookieTTL = 10 * time.Minute

// googleProvider is the real implementation.
type googleProvider struct {
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
	clientID string
}

// NewGoogleProvider builds a provider against Google's live endpoints.
func NewGoogleProvider(ctx context.Context, clientID, clientSecret, redirectURL string) (GoogleProvider, error) {
	provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
	if err != nil {
		return nil, fmt.Errorf("discover google oidc: %w", err)
	}
	return &googleProvider{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     googleoauth.Endpoint,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		clientID: clientID,
	}, nil
}

func (g *googleProvider) AuthURL(state, codeVerifier string) string {
	return g.oauth.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("code_challenge", pkceChallenge(codeVerifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	)
}

func (g *googleProvider) Exchange(ctx context.Context, code, codeVerifier string) (GoogleIdentity, error) {
	token, err := g.oauth.Exchange(ctx, code,
		oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("exchange google code: %w", err)
	}

	rawID, ok := token.Extra("id_token").(string)
	if !ok {
		return GoogleIdentity{}, errors.New("google returned no id_token")
	}

	// Verifies the signature, the issuer and that the token was minted for
	// this client — without which anyone's Google token would be accepted.
	idToken, err := g.verifier.Verify(ctx, rawID)
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("verify id_token: %w", err)
	}

	var claims struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		GivenName     string `json:"given_name"`
		FamilyName    string `json:"family_name"`
		Picture       string `json:"picture"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return GoogleIdentity{}, fmt.Errorf("read id_token claims: %w", err)
	}

	return GoogleIdentity{
		Sub:           claims.Sub,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		GivenName:     claims.GivenName,
		FamilyName:    claims.FamilyName,
		Picture:       claims.Picture,
	}, nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// SignInWithGoogle finds or creates the account a Google identity belongs to.
//
// The matching rules are the security-critical part of Google sign-in:
//   - a known sub is the same person, always;
//   - an email match counts only when Google says the address is verified;
//   - if the local account was itself verified, the two are the same person
//     and are simply linked;
//   - if it was NOT verified, someone may have registered an address they do
//     not own. Google has just proved ownership, so the unproven password and
//     every session it opened are destroyed before linking.
func (s *Service) SignInWithGoogle(ctx context.Context, id GoogleIdentity) (int64, error) {
	if !id.EmailVerified {
		return 0, httpx.Errorf(http.StatusForbidden, "google_email_unverified",
			"Google has not verified that email address.")
	}
	if id.Sub == "" {
		return 0, errors.New("google identity has no subject")
	}

	email := NormalizeEmail(id.Email)
	now := s.now().UTC()

	if user, err := s.q.GetUserByGoogleSub(ctx, &id.Sub); err == nil {
		if user.Status != "active" {
			return 0, httpx.Errorf(http.StatusForbidden, "account_suspended",
				"This account has been suspended. Please contact support.")
		}
		return user.ID, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("look up google sub: %w", err)
	}

	existing, err := s.q.GetUserByEmail(ctx, email)
	switch {
	case err == nil:
		if existing.Status != "active" {
			return 0, httpx.Errorf(http.StatusForbidden, "account_suspended",
				"This account has been suspended. Please contact support.")
		}

		picture := nilIfEmpty(id.Picture)

		if existing.EmailVerifiedAt != nil {
			if err := s.q.LinkGoogle(ctx, sqlc.LinkGoogleParams{
				ID: existing.ID, GoogleSub: &id.Sub, AvatarUrl: picture,
			}); err != nil {
				return 0, fmt.Errorf("link google account: %w", err)
			}
			return existing.ID, nil
		}

		// Pre-account takeover defence.
		if err := s.q.ClearPasswordAndLinkGoogle(ctx, sqlc.ClearPasswordAndLinkGoogleParams{
			ID: existing.ID, GoogleSub: &id.Sub, VerifiedAt: now, AvatarUrl: picture,
		}); err != nil {
			return 0, fmt.Errorf("take over unverified account: %w", err)
		}
		if err := s.sessions.DeleteAllForUser(ctx, existing.ID); err != nil {
			return 0, err
		}
		// Any pending reset or verify link the squatter holds is dead too.
		for _, purpose := range []string{PurposeVerifyEmail, PurposeResetPassword} {
			if err := s.q.InvalidateUserTokens(ctx, sqlc.InvalidateUserTokensParams{
				UserID: existing.ID, Purpose: purpose, Now: now,
			}); err != nil {
				return 0, fmt.Errorf("invalidate pending tokens: %w", err)
			}
		}
		return existing.ID, nil

	case errors.Is(err, pgx.ErrNoRows):
		user, err := s.q.CreateUser(ctx, sqlc.CreateUserParams{
			Email:           email,
			GoogleSub:       &id.Sub,
			FirstName:       truncateName(firstOr(id.GivenName, "Guest")),
			LastName:        truncateName(firstOr(id.FamilyName, "")),
			AvatarUrl:       nilIfEmpty(id.Picture),
			EmailVerifiedAt: &now,
		})
		if err != nil {
			return 0, fmt.Errorf("create google user: %w", err)
		}
		return user.ID, nil

	default:
		return 0, fmt.Errorf("look up email: %w", err)
	}
}

// StartSession opens a session for a user id.
func (s *Service) StartSession(ctx context.Context, userID int64) (string, error) {
	return s.sessions.Create(ctx, userID)
}

// --- handlers --------------------------------------------------------------

// oauthState is what the short-lived cookie carries between the two legs.
type oauthState struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	Next     string `json:"next"`
}

func (h *Handlers) googleStart(w http.ResponseWriter, r *http.Request) {
	if h.provider == nil {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "google_disabled",
			"Google sign-in is not configured."))
		return
	}

	state, err := randomString()
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	verifier, err := randomString()
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	payload, err := json.Marshal(oauthState{
		State:    state,
		Verifier: verifier,
		Next:     safeNext(r.URL.Query().Get("next")),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     OAuthCookieName,
		Value:    base64.RawURLEncoding.EncodeToString(payload),
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(oauthCookieTTL.Seconds()),
	})

	http.Redirect(w, r, h.provider.AuthURL(state, verifier), http.StatusFound)
}

func (h *Handlers) googleCallback(w http.ResponseWriter, r *http.Request) {
	if h.provider == nil {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusNotFound, "google_disabled",
			"Google sign-in is not configured."))
		return
	}

	// Whatever happens, the one-shot cookie is spent.
	defer h.clearOAuthCookie(w)

	saved, err := h.readOAuthCookie(r)
	if err != nil {
		h.failGoogle(w, r, "oauth_state")
		return
	}

	// Comparing the callback's state against the cookie is what stops a
	// forged callback from logging someone into an attacker's account.
	if q := r.URL.Query().Get("state"); q == "" || q != saved.State {
		h.failGoogle(w, r, "oauth_state")
		return
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		h.failGoogle(w, r, "google_denied")
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		h.failGoogle(w, r, "oauth_state")
		return
	}

	identity, err := h.provider.Exchange(r.Context(), code, saved.Verifier)
	if err != nil {
		httpx.LoggerFrom(r.Context()).Error("google exchange failed", "error", err)
		h.failGoogle(w, r, "google_exchange")
		return
	}

	userID, err := h.svc.SignInWithGoogle(r.Context(), identity)
	if err != nil {
		var apiErr *httpx.Error
		if errors.As(err, &apiErr) {
			h.failGoogle(w, r, apiErr.Code)
			return
		}
		httpx.LoggerFrom(r.Context()).Error("google sign-in failed", "error", err)
		h.failGoogle(w, r, "internal_error")
		return
	}

	token, err := h.svc.StartSession(r.Context(), userID)
	if err != nil {
		httpx.LoggerFrom(r.Context()).Error("starting session failed", "error", err)
		h.failGoogle(w, r, "internal_error")
		return
	}

	httpx.SetSessionCookie(w, token, h.secure)
	http.Redirect(w, r, h.svc.cfg.AppBaseURL+safeNext(saved.Next), http.StatusFound)
}

func (h *Handlers) readOAuthCookie(r *http.Request) (oauthState, error) {
	cookie, err := r.Cookie(OAuthCookieName)
	if err != nil {
		return oauthState{}, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return oauthState{}, err
	}
	var saved oauthState
	if err := json.Unmarshal(raw, &saved); err != nil {
		return oauthState{}, err
	}
	if saved.State == "" || saved.Verifier == "" {
		return oauthState{}, errors.New("incomplete oauth cookie")
	}
	return saved, nil
}

func (h *Handlers) clearOAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// failGoogle sends the browser back to the login page with a code the
// frontend turns into a readable message.
func (h *Handlers) failGoogle(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r,
		h.svc.cfg.AppBaseURL+"/login?error="+url.QueryEscape(code),
		http.StatusFound)
}

// safeNext keeps only same-site paths. "//evil.example" is a protocol-
// relative URL, and "/\evil.example" is treated as one by some browsers, so
// both are rejected along with anything absolute.
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") {
		return "/"
	}
	if strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return "/"
	}
	if u, err := url.Parse(next); err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return next
}

func randomString() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate random value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// truncateName trims a name to what the column holds. Our own signup form
// refuses a longer one, but Google's answer is not ours to refuse: rejecting
// it would lock that person out of the only sign-in they have.
func truncateName(name string) string {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) <= MaxNameRunes {
		return name
	}
	return string([]rune(name)[:MaxNameRunes])
}

func firstOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
