package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
)

// Token purposes, matching the auth_tokens.purpose check constraint.
const (
	PurposeVerifyEmail   = "verify_email"
	PurposeResetPassword = "reset_password"
)

// Token lifetimes. A reset token is short-lived because it is the one thing
// that can take an account over.
const (
	VerifyEmailTTL   = 24 * time.Hour
	ResetPasswordTTL = time.Hour
)

const tokenBytes = 32

// IssueToken mints a single-use token for purpose and returns the raw value
// to put in an email. Only its SHA-256 is stored, so the database never holds
// anything that could be mailed to a user.
//
// Any unused token of the same purpose is invalidated first: an old link
// sitting in an inbox stops working as soon as a new one is sent.
func (s *Service) IssueToken(ctx context.Context, userID int64, purpose string) (string, error) {
	return s.issueToken(ctx, s.q, userID, purpose)
}

// issueToken is the form that can run inside a transaction.
func (s *Service) issueToken(ctx context.Context, q *sqlc.Queries, userID int64, purpose string) (string, error) {
	ttl, err := ttlFor(purpose)
	if err != nil {
		return "", err
	}

	now := s.now().UTC()
	if err := q.InvalidateUserTokens(ctx, sqlc.InvalidateUserTokensParams{
		UserID:  userID,
		Purpose: purpose,
		Now:     now,
	}); err != nil {
		return "", fmt.Errorf("invalidate previous %s tokens: %w", purpose, err)
	}

	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)

	if _, err := q.CreateAuthToken(ctx, sqlc.CreateAuthTokenParams{
		UserID:    userID,
		Purpose:   purpose,
		TokenHash: hashToken(raw),
		ExpiresAt: now.Add(ttl),
	}); err != nil {
		return "", fmt.Errorf("store %s token: %w", purpose, err)
	}
	return raw, nil
}

func ttlFor(purpose string) (time.Duration, error) {
	switch purpose {
	case PurposeVerifyEmail:
		return VerifyEmailTTL, nil
	case PurposeResetPassword:
		return ResetPasswordTTL, nil
	default:
		return 0, fmt.Errorf("unknown token purpose %q", purpose)
	}
}

func hashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
