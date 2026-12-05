// Package session keeps login sessions in Redis, keyed by an opaque random
// token. Server-side sessions are what make logout and suspension take effect
// immediately — a signed token could not be withdrawn.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrNotFound means the token names no live session.
var ErrNotFound = errors.New("session not found")

const (
	// TTL is how long an idle session survives.
	TTL = 30 * 24 * time.Hour
	// refreshAfter is how stale last_seen must be before a lookup slides the
	// TTL. Without it every request would write to Redis.
	refreshAfter = time.Hour

	tokenBytes = 32

	sessionKeyPrefix = "session:"
	userKeyPrefix    = "user_sessions:"

	fieldUserID    = "user_id"
	fieldCreatedAt = "created_at"
	fieldLastSeen  = "last_seen"
)

// Store creates, reads and revokes sessions.
type Store struct {
	rdb *redis.Client
	now func() time.Time
}

// NewStore builds a Store. now is injectable so tests can wind the clock.
func NewStore(rdb *redis.Client, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{rdb: rdb, now: now}
}

// Create starts a session and returns the token for the cookie. Only the
// token's SHA-256 reaches Redis, so a dump of the database does not hand
// anyone a working session.
func (s *Store) Create(ctx context.Context, userID int64) (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	now := s.now().UTC()

	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, sessionKey(token), map[string]any{
		fieldUserID:    userID,
		fieldCreatedAt: now.Format(time.RFC3339Nano),
		fieldLastSeen:  now.Format(time.RFC3339Nano),
	})
	pipe.Expire(ctx, sessionKey(token), TTL)
	pipe.SAdd(ctx, userKey(userID), hashToken(token))
	pipe.Expire(ctx, userKey(userID), TTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", fmt.Errorf("store session: %w", err)
	}
	return token, nil
}

// Lookup returns the session's user, sliding the TTL when the session has
// been in use for more than an hour. refreshed reports whether it did, so the
// caller can slide the browser's copy of the expiry by the same amount.
func (s *Store) Lookup(ctx context.Context, token string) (userID int64, refreshed bool, err error) {
	if token == "" {
		return 0, false, ErrNotFound
	}
	key := sessionKey(token)

	values, err := s.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return 0, false, fmt.Errorf("read session: %w", err)
	}
	if len(values) == 0 {
		return 0, false, ErrNotFound
	}

	userID, err = strconv.ParseInt(values[fieldUserID], 10, 64)
	if err != nil {
		return 0, false, ErrNotFound
	}

	now := s.now().UTC()
	lastSeen, err := time.Parse(time.RFC3339Nano, values[fieldLastSeen])
	if err != nil || now.Sub(lastSeen) >= refreshAfter {
		pipe := s.rdb.TxPipeline()
		pipe.HSet(ctx, key, fieldLastSeen, now.Format(time.RFC3339Nano))
		pipe.Expire(ctx, key, TTL)
		pipe.Expire(ctx, userKey(userID), TTL)
		if _, err := pipe.Exec(ctx); err != nil {
			return 0, false, fmt.Errorf("refresh session: %w", err)
		}
		refreshed = true
	}
	return userID, refreshed, nil
}

// Delete ends one session — what logout does.
func (s *Store) Delete(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	key := sessionKey(token)

	userID, err := s.rdb.HGet(ctx, key, fieldUserID).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("read session: %w", err)
	}

	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, key)
	if err == nil {
		pipe.SRem(ctx, userKey(userID), hashToken(token))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteAllForUser logs a user out everywhere. Suspension and password reset
// both rely on it.
func (s *Store) DeleteAllForUser(ctx context.Context, userID int64) error {
	hashes, err := s.rdb.SMembers(ctx, userKey(userID)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("list sessions: %w", err)
	}

	pipe := s.rdb.TxPipeline()
	for _, h := range hashes {
		pipe.Del(ctx, sessionKeyPrefix+h)
	}
	pipe.Del(ctx, userKey(userID))
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("delete sessions: %w", err)
	}
	return nil
}

func sessionKey(token string) string { return sessionKeyPrefix + hashToken(token) }

func userKey(userID int64) string {
	return userKeyPrefix + strconv.FormatInt(userID, 10)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
