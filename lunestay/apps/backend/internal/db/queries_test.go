package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

func strptr(s string) *string { return &s }

// newUser inserts a password user and returns its id.
func newUser(t *testing.T, q *sqlc.Queries, email string) int64 {
	t.Helper()
	user, err := q.CreateUser(context.Background(), sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: strptr("bcrypt-hash"),
		FirstName:    "Ann",
		LastName:     "Mwangi",
	})
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", email, err)
	}
	return user.ID
}

func TestGetUserByEmailCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(testutil.DB(t))

	id := newUser(t, q, "ann@example.com")

	for _, lookup := range []string{"ann@example.com", "ANN@EXAMPLE.COM", "Ann@Example.Com"} {
		got, err := q.GetUserByEmail(ctx, lookup)
		if err != nil {
			t.Fatalf("GetUserByEmail(%q): %v", lookup, err)
		}
		if got.ID != id {
			t.Errorf("GetUserByEmail(%q).ID = %d, want %d", lookup, got.ID, id)
		}
	}
}

func TestGetUserByEmailUnknown(t *testing.T) {
	q := sqlc.New(testutil.DB(t))

	_, err := q.GetUserByEmail(context.Background(), "nobody@example.com")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("want pgx.ErrNoRows for an unknown email, got %v", err)
	}
}

func TestConsumeAuthTokenSingleUse(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)
	q := sqlc.New(pool)

	userID := newUser(t, q, "tok@example.com")
	now := time.Now().UTC()
	hash := []byte("0123456789abcdef0123456789abcdef")

	if _, err := q.CreateAuthToken(ctx, sqlc.CreateAuthTokenParams{
		UserID:    userID,
		Purpose:   "verify_email",
		TokenHash: hash,
		ExpiresAt: now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}

	got, err := q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hash,
		Purpose:   "verify_email",
		Now:       now,
	})
	if err != nil {
		t.Fatalf("first ConsumeAuthToken: %v", err)
	}
	if got != userID {
		t.Errorf("ConsumeAuthToken returned user %d, want %d", got, userID)
	}

	_, err = q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hash,
		Purpose:   "verify_email",
		Now:       now,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a second use must not succeed; got %v", err)
	}
}

func TestConsumeAuthTokenRejectsExpired(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(testutil.DB(t))

	userID := newUser(t, q, "exp@example.com")
	now := time.Now().UTC()
	hash := []byte("expired-token-hash-expired-token")

	if _, err := q.CreateAuthToken(ctx, sqlc.CreateAuthTokenParams{
		UserID:    userID,
		Purpose:   "reset_password",
		TokenHash: hash,
		ExpiresAt: now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}

	_, err := q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hash,
		Purpose:   "reset_password",
		Now:       now,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("an expired token must not be consumable; got %v", err)
	}
}

func TestConsumeAuthTokenRejectsWrongPurpose(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(testutil.DB(t))

	userID := newUser(t, q, "purpose@example.com")
	now := time.Now().UTC()
	hash := []byte("purpose-token-hash-purpose-token")

	if _, err := q.CreateAuthToken(ctx, sqlc.CreateAuthTokenParams{
		UserID:    userID,
		Purpose:   "verify_email",
		TokenHash: hash,
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}

	// A verification token must not double as a password reset.
	_, err := q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hash,
		Purpose:   "reset_password",
		Now:       now,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a token must only work for its own purpose; got %v", err)
	}
}

func TestInvalidateUserTokens(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(testutil.DB(t))

	userID := newUser(t, q, "inv@example.com")
	now := time.Now().UTC()
	hash := []byte("invalidate-hash-invalidate-hash!")

	if _, err := q.CreateAuthToken(ctx, sqlc.CreateAuthTokenParams{
		UserID:    userID,
		Purpose:   "verify_email",
		TokenHash: hash,
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}

	if err := q.InvalidateUserTokens(ctx, sqlc.InvalidateUserTokensParams{
		UserID:  userID,
		Purpose: "verify_email",
		Now:     now,
	}); err != nil {
		t.Fatalf("InvalidateUserTokens: %v", err)
	}

	_, err := q.ConsumeAuthToken(ctx, sqlc.ConsumeAuthTokenParams{
		TokenHash: hash,
		Purpose:   "verify_email",
		Now:       now,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("an invalidated token must not be consumable; got %v", err)
	}
}
