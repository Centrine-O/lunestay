// Package auth owns signing up, logging in, proving an email address and
// recovering a password.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	mailer "github.com/Centrine-O/lunestay/apps/backend/internal/mail"
	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
)

// Password rules. The maximum is bcrypt's: it silently ignores bytes past
// 72, which would make a long password weaker than it looks.
const (
	MinPasswordLength = 10
	MaxPasswordBytes  = 72
	BcryptCost        = 12
)

// MaxNameRunes is what the first_name and last_name columns hold.
const MaxNameRunes = 100

// dummyHash is compared against when no account matched, so an unknown email
// costs the same time as a wrong password and cannot be detected by timing.
var dummyHash = mustHash("a password nobody has, used only for timing")

func mustHash(s string) []byte {
	h, err := bcrypt.GenerateFromPassword([]byte(s), BcryptCost)
	if err != nil {
		panic("auth: cannot build the timing hash: " + err.Error())
	}
	return h
}

// Service carries out the account operations. Handlers translate HTTP;
// everything that decides anything lives here.
type Service struct {
	q        *sqlc.Queries
	pool     *pgxpool.Pool
	sessions *session.Store
	mail     mailer.Mailer
	cfg      config.Config
	now      func() time.Time
}

// NewService builds the service.
func NewService(q *sqlc.Queries, pool *pgxpool.Pool, sessions *session.Store, m mailer.Mailer, cfg config.Config, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: q, pool: pool, sessions: sessions, mail: m, cfg: cfg, now: now}
}

// SignupInput is a new-account request.
type SignupInput struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// Signup creates an account and sends a verification link.
//
// It reports nothing about whether the address was already taken: an address
// that exists gets a "someone tried to sign up" mail instead, and the caller
// sees the same 202 either way. That is what keeps signup from being an
// account-existence oracle.
func (s *Service) Signup(ctx context.Context, in SignupInput) error {
	email := NormalizeEmail(in.Email)

	fields := map[string]string{}
	if err := validateEmail(email); err != nil {
		fields["email"] = err.Error()
	}
	if err := validateName(in.FirstName); err != nil {
		fields["first_name"] = err.Error()
	}
	if err := validateName(in.LastName); err != nil {
		fields["last_name"] = err.Error()
	}
	if err := validatePassword(in.Password); err != nil {
		var apiErr *httpx.Error
		if errors.As(err, &apiErr) && apiErr.Code == "password_too_long" {
			return apiErr
		}
		fields["password"] = err.Error()
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}

	// Hashed before the lookup, not after it, and on every path. bcrypt at
	// this cost is a few hundred milliseconds, so hashing only when a row is
	// about to be created made a registered address answer measurably sooner
	// than a fresh one - the same answer either way, timed apart. This is the
	// counterpart of the dummy hash Login compares against.
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), BcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	hashStr := string(hash)

	existing, err := s.q.GetUserByEmail(ctx, email)
	switch {
	case err == nil:
		s.sendSignupAttempt(ctx, existing)
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		// Fall through and create the account.
	default:
		return fmt.Errorf("look up email: %w", err)
	}

	var created sqlc.User
	var token string

	// The account and its verification token are written together: a user
	// who exists but can never prove their address is worse than neither.
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
			Email:        email,
			PasswordHash: &hashStr,
			FirstName:    strings.TrimSpace(in.FirstName),
			LastName:     strings.TrimSpace(in.LastName),
		})
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		created = user

		token, err = s.issueToken(ctx, q, user.ID, PurposeVerifyEmail)
		return err
	})
	if err != nil {
		// Two signups racing on the same address: the loser behaves like
		// any other repeat signup.
		if isUniqueViolation(err) {
			if existing, lookupErr := s.q.GetUserByEmail(ctx, email); lookupErr == nil {
				s.sendSignupAttempt(ctx, existing)
				return nil
			}
		}
		return err
	}

	s.sendVerification(ctx, created, token)
	return nil
}

// Login checks a password and starts a session.
func (s *Service) Login(ctx context.Context, email, password string) (sqlc.User, string, error) {
	email = NormalizeEmail(email)

	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, "", fmt.Errorf("look up email: %w", err)
		}
		// Spend the same work as a real comparison would.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return sqlc.User{}, "", errInvalidCredentials()
	}

	// A Google-only account has no password to check.
	if user.PasswordHash == nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return sqlc.User{}, "", errInvalidCredentials()
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		return sqlc.User{}, "", errInvalidCredentials()
	}

	// Checked only after the password, so suspension is not an oracle for
	// which addresses are registered.
	if user.Status != "active" {
		return sqlc.User{}, "", httpx.Errorf(http.StatusForbidden, "account_suspended",
			"This account has been suspended. Please contact support.")
	}

	token, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return sqlc.User{}, "", err
	}
	return user, token, nil
}

// VerifyEmail consumes a verification token, marks the address proven and
// logs the user in.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string) (sqlc.User, string, error) {
	now := s.now().UTC()

	userID, err := s.q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hashToken(rawToken),
		Purpose:   PurposeVerifyEmail,
		Now:       now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, "", errInvalidToken()
		}
		return sqlc.User{}, "", fmt.Errorf("consume verification token: %w", err)
	}

	if err := s.q.SetEmailVerified(ctx, sqlc.SetEmailVerifiedParams{ID: userID, VerifiedAt: now}); err != nil {
		return sqlc.User{}, "", fmt.Errorf("mark email verified: %w", err)
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return sqlc.User{}, "", fmt.Errorf("load user: %w", err)
	}
	if user.Status != "active" {
		return sqlc.User{}, "", httpx.Errorf(http.StatusForbidden, "account_suspended",
			"This account has been suspended. Please contact support.")
	}

	token, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return sqlc.User{}, "", err
	}
	return user, token, nil
}

// ResendVerification sends a fresh verification link. It is a no-op for an
// address that is already proven.
func (s *Service) ResendVerification(ctx context.Context, userID int64) error {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("load user: %w", err)
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}

	token, err := s.IssueToken(ctx, user.ID, PurposeVerifyEmail)
	if err != nil {
		return err
	}
	s.sendVerification(ctx, user, token)
	return nil
}

// ForgotPassword sends a reset link when the address has an account, and
// does nothing visible when it does not.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email = NormalizeEmail(email)

	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("look up email: %w", err)
	}
	// A suspended account should not be recoverable by its holder.
	if user.Status != "active" {
		return nil
	}

	token, err := s.IssueToken(ctx, user.ID, PurposeResetPassword)
	if err != nil {
		return err
	}

	subject, html, text, err := mailer.Render("reset_password", s.mailData(user, "/reset-password?token="+token))
	if err != nil {
		return err
	}
	s.send(ctx, user.Email, subject, html, text)
	return nil
}

// ResetPassword sets a new password from a reset token and signs the user
// out everywhere, because a reset is how a compromised account is recovered.
func (s *Service) ResetPassword(ctx context.Context, rawToken, password string) error {
	if err := validatePassword(password); err != nil {
		var apiErr *httpx.Error
		if errors.As(err, &apiErr) && apiErr.Code == "password_too_long" {
			return apiErr
		}
		return httpx.ValidationError(map[string]string{"password": err.Error()})
	}

	now := s.now().UTC()
	userID, err := s.q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hashToken(rawToken),
		Purpose:   PurposeResetPassword,
		Now:       now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidToken()
		}
		return fmt.Errorf("consume reset token: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	hashStr := string(hash)

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("load user: %w", err)
	}

	// Revoked before the new password is written, not after. A reset is how
	// a compromised account is recovered, so the one outcome to rule out is
	// a password that changed while the attacker's sessions survived. This
	// order can only fail the safe way: the user is signed out everywhere
	// and their old password still works, so they can simply try again.
	if err := s.sessions.DeleteAllForUser(ctx, userID); err != nil {
		return err
	}

	if err := s.q.SetPasswordHash(ctx, sqlc.SetPasswordHashParams{ID: userID, PasswordHash: &hashStr}); err != nil {
		return fmt.Errorf("store password: %w", err)
	}

	// Past this point the reset has happened. Nothing below may turn it into
	// an error, or the user is told to try again with a password that has
	// already changed - and the token is spent, so they cannot.
	// Proving the address also proves it: a reset verifies the email too.
	if user.EmailVerifiedAt == nil {
		if err := s.q.SetEmailVerified(ctx, sqlc.SetEmailVerifiedParams{ID: userID, VerifiedAt: now}); err != nil {
			httpx.LoggerFrom(ctx).Error("mark email verified after reset", "error", err)
		}
	}

	subject, html, text, err := mailer.Render("password_changed", s.mailData(user, "/forgot-password"))
	if err != nil {
		httpx.LoggerFrom(ctx).Error("render password_changed mail", "error", err)
		return nil
	}
	s.send(ctx, user.Email, subject, html, text)
	return nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, token)
}

// LoadCurrentUser is the UserLoader the session middleware uses.
func (s *Service) LoadCurrentUser(ctx context.Context, id int64) (httpx.CurrentUser, error) {
	user, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		return httpx.CurrentUser{}, err
	}
	return httpx.CurrentUser{
		ID:            user.ID,
		Role:          user.Role,
		Status:        user.Status,
		EmailVerified: user.EmailVerifiedAt != nil,
		IsHost:        user.IsHost,
	}, nil
}

// --- helpers ---------------------------------------------------------------

// inTx runs fn inside a transaction with its own Queries.
func (s *Service) inTx(ctx context.Context, fn func(*sqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (s *Service) mailData(user sqlc.User, path string) map[string]any {
	return map[string]any{
		"FirstName": user.FirstName,
		"Link":      s.cfg.AppBaseURL + path,
		"AppURL":    s.cfg.AppBaseURL,
	}
}

func (s *Service) sendVerification(ctx context.Context, user sqlc.User, token string) {
	subject, html, text, err := mailer.Render("verify_email", s.mailData(user, "/verify-email?token="+token))
	if err != nil {
		httpx.LoggerFrom(ctx).Error("render verification mail", "error", err)
		return
	}
	s.send(ctx, user.Email, subject, html, text)
}

func (s *Service) sendSignupAttempt(ctx context.Context, user sqlc.User) {
	subject, html, text, err := mailer.Render("signup_attempt", s.mailData(user, "/forgot-password"))
	if err != nil {
		httpx.LoggerFrom(ctx).Error("render signup-attempt mail", "error", err)
		return
	}
	s.send(ctx, user.Email, subject, html, text)
}

// send delivers a message. A mail failure is logged but never surfaced: it
// would otherwise tell the caller whether the address exists.
func (s *Service) send(ctx context.Context, to, subject, html, text string) {
	if s.mail == nil {
		return
	}
	err := s.mail.Send(ctx, mailer.Message{To: to, Subject: subject, HTML: html, Text: text})
	if err != nil {
		httpx.LoggerFrom(ctx).Error("send mail", "error", err, "subject", subject)
	}
}

// NormalizeEmail is the one spelling an address is stored and compared under.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func validateEmail(email string) error {
	if email == "" {
		return errors.New("Enter your email address.")
	}
	if len(email) > 255 {
		return errors.New("That email address is too long.")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return errors.New("That doesn't look like an email address.")
	}
	return nil
}

func validateName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("This field is required.")
	}
	if utf8.RuneCountInString(name) > MaxNameRunes {
		return fmt.Errorf("Please keep this under %d characters.", MaxNameRunes)
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) > MaxPasswordBytes {
		return httpx.Errorf(http.StatusBadRequest, "password_too_long",
			fmt.Sprintf("Please use a password of %d bytes or fewer.", MaxPasswordBytes))
	}
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fmt.Errorf("Please use at least %d characters.", MinPasswordLength)
	}
	return nil
}

func errInvalidCredentials() error {
	return httpx.Errorf(http.StatusUnauthorized, "invalid_credentials",
		"That email and password don't match an account.")
}

func errInvalidToken() error {
	return httpx.Errorf(http.StatusBadRequest, "invalid_token",
		"That link is no longer valid. Please request a new one.")
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}
