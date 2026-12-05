// Package admin holds the moderation actions. Phase 1 has no admin UI:
// these reach the world through the API and the CLI only.
package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
)

// ErrNotFound means no account matched.
var ErrNotFound = errors.New("user not found")

// Service carries out admin actions.
type Service struct {
	q        *sqlc.Queries
	sessions *session.Store
}

// NewService builds the service.
func NewService(q *sqlc.Queries, sessions *session.Store) *Service {
	return &Service{q: q, sessions: sessions}
}

// FindByEmail looks an account up, so suspension has an id to work with.
func (s *Service) FindByEmail(ctx context.Context, email string) (sqlc.User, error) {
	user, err := s.q.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, ErrNotFound
		}
		return sqlc.User{}, fmt.Errorf("look up user: %w", err)
	}
	return user, nil
}

// Promote makes an account an admin. There is no admin signup; this is the
// only way the first one is created.
func (s *Service) Promote(ctx context.Context, email string) error {
	user, err := s.FindByEmail(ctx, email)
	if err != nil {
		return err
	}
	if err := s.q.SetRole(ctx, sqlc.SetRoleParams{ID: user.ID, Role: "admin"}); err != nil {
		return fmt.Errorf("promote user: %w", err)
	}
	return nil
}

// Suspend blocks an account and signs it out everywhere at once. Without the
// session revocation, suspension would only take effect at the next login.
func (s *Service) Suspend(ctx context.Context, userID int64) error {
	if err := s.setStatus(ctx, userID, "suspended"); err != nil {
		return err
	}
	return s.sessions.DeleteAllForUser(ctx, userID)
}

// Unsuspend restores an account.
func (s *Service) Unsuspend(ctx context.Context, userID int64) error {
	return s.setStatus(ctx, userID, "active")
}

func (s *Service) setStatus(ctx context.Context, userID int64, status string) error {
	if _, err := s.q.GetUserByID(ctx, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Errorf(http.StatusNotFound, "not_found", "No such user.")
		}
		return fmt.Errorf("load user: %w", err)
	}
	if err := s.q.SetStatus(ctx, sqlc.SetStatusParams{ID: userID, Status: status}); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	return nil
}
