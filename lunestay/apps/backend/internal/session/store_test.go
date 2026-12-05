package session_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/session"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

// clock is a hand-wound time source, so TTL behaviour is tested without
// waiting for real hours to pass.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func newStore(t *testing.T) (*session.Store, *clock) {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	return session.NewStore(testutil.Redis(t), c.now), c
}

func TestCreateThenLookup(t *testing.T) {
	ctx := context.Background()
	store, _ := newStore(t)

	token, err := store.Create(ctx, 42)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if token == "" {
		t.Fatal("Create returned an empty token")
	}

	userID, _, err := store.Lookup(ctx, token)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if userID != 42 {
		t.Errorf("Lookup returned user %d, want 42", userID)
	}
}

func TestLookupUnknownToken(t *testing.T) {
	store, _ := newStore(t)

	_, _, err := store.Lookup(context.Background(), "not-a-real-token")
	if !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("want session.ErrNotFound, got %v", err)
	}
}

func TestDeleteEndsTheSession(t *testing.T) {
	ctx := context.Background()
	store, _ := newStore(t)

	token, err := store.Create(ctx, 7)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.Delete(ctx, token); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, _, err := store.Lookup(ctx, token); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("want ErrNotFound after Delete, got %v", err)
	}
}

func TestDeleteAllForUserEndsEverySession(t *testing.T) {
	ctx := context.Background()
	store, _ := newStore(t)

	first, err := store.Create(ctx, 9)
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	second, err := store.Create(ctx, 9)
	if err != nil {
		t.Fatalf("Create second: %v", err)
	}
	other, err := store.Create(ctx, 10)
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}

	if err := store.DeleteAllForUser(ctx, 9); err != nil {
		t.Fatalf("DeleteAllForUser: %v", err)
	}

	for _, token := range []string{first, second} {
		if _, _, err := store.Lookup(ctx, token); !errors.Is(err, session.ErrNotFound) {
			t.Errorf("session for user 9 survived DeleteAllForUser: %v", err)
		}
	}
	if _, _, err := store.Lookup(ctx, other); err != nil {
		t.Errorf("another user's session must survive; got %v", err)
	}
}

func TestLookupSlidesTTL(t *testing.T) {
	ctx := context.Background()
	rdb := testutil.Redis(t)
	c := &clock{t: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	store := session.NewStore(rdb, c.now)

	token, err := store.Create(ctx, 1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	key := "session:" + hashHex(token)
	if err := rdb.PExpire(ctx, key, 10*24*time.Hour).Err(); err != nil {
		t.Fatalf("shrink ttl: %v", err)
	}

	// Within the hour the session is not touched...
	c.add(30 * time.Minute)
	if _, _, err := store.Lookup(ctx, token); err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if ttl := rdb.TTL(ctx, key).Val(); ttl > 11*24*time.Hour {
		t.Errorf("TTL = %v; a lookup inside the hour should not refresh it", ttl)
	}

	// ...but after an hour of use it is extended back to 30 days.
	c.add(2 * time.Hour)
	if _, _, err := store.Lookup(ctx, token); err != nil {
		t.Fatalf("Lookup after 2h: %v", err)
	}
	ttl := rdb.TTL(ctx, key).Val()
	if ttl < 29*24*time.Hour || ttl > 30*24*time.Hour {
		t.Errorf("TTL = %v, want about 30 days after the sliding refresh", ttl)
	}
}

func TestRawTokenIsNeverStored(t *testing.T) {
	ctx := context.Background()
	rdb := testutil.Redis(t)
	store := session.NewStore(rdb, time.Now)

	token, err := store.Create(ctx, 5)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	keys, err := rdb.Keys(ctx, "*").Result()
	if err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected the session to be stored somewhere")
	}
	for _, key := range keys {
		if strings.Contains(key, token) {
			t.Errorf("key %q contains the raw session token", key)
		}
		if value, err := rdb.Get(ctx, key).Result(); err == nil && strings.Contains(value, token) {
			t.Errorf("value at %q contains the raw session token", key)
		}
	}
}

func hashHex(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
