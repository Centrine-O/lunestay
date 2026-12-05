package httpx_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

func TestRateLimiterAllowsUpToTheLimit(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	limiter := httpx.NewRateLimiter(testutil.Redis(t), func() time.Time { return now })

	const limit = 3
	window := 15 * time.Minute

	for i := 1; i <= limit; i++ {
		ok, retryAfter, err := limiter.Allow(ctx, "login:ann@example.com", limit, window)
		if err != nil {
			t.Fatalf("Allow #%d: %v", i, err)
		}
		if !ok {
			t.Fatalf("attempt %d of %d was denied", i, limit)
		}
		if retryAfter != 0 {
			t.Errorf("retryAfter = %v on an allowed attempt, want 0", retryAfter)
		}
	}

	ok, retryAfter, err := limiter.Allow(ctx, "login:ann@example.com", limit, window)
	if err != nil {
		t.Fatalf("Allow over limit: %v", err)
	}
	if ok {
		t.Fatal("the attempt past the limit should have been denied")
	}
	if retryAfter <= 0 || retryAfter > window {
		t.Errorf("retryAfter = %v, want something inside the window", retryAfter)
	}
}

func TestRateLimiterResetsInTheNextWindow(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	limiter := httpx.NewRateLimiter(testutil.Redis(t), func() time.Time { return clock() })

	const limit = 2
	window := time.Hour

	for i := 0; i < limit; i++ {
		if ok, _, err := limiter.Allow(ctx, "signup:9.9.9.9", limit, window); err != nil || !ok {
			t.Fatalf("attempt %d: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, _, err := limiter.Allow(ctx, "signup:9.9.9.9", limit, window); err != nil || ok {
		t.Fatalf("expected denial at the limit; ok=%v err=%v", ok, err)
	}

	// Move into the next fixed window.
	now = now.Add(window)
	if ok, _, err := limiter.Allow(ctx, "signup:9.9.9.9", limit, window); err != nil || !ok {
		t.Fatalf("a new window should allow again; ok=%v err=%v", ok, err)
	}
}

func TestRateLimiterKeysAreIndependent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	limiter := httpx.NewRateLimiter(testutil.Redis(t), func() time.Time { return now })

	if ok, _, _ := limiter.Allow(ctx, "login:ann@example.com", 1, time.Hour); !ok {
		t.Fatal("first key should be allowed")
	}
	if ok, _, _ := limiter.Allow(ctx, "login:ann@example.com", 1, time.Hour); ok {
		t.Fatal("first key should now be denied")
	}
	if ok, _, _ := limiter.Allow(ctx, "login:ben@example.com", 1, time.Hour); !ok {
		t.Fatal("a different key must have its own budget")
	}
}

// A caller-supplied email reaches the limiter key before validation, and a
// request body may be a megabyte. The key material must not reach Redis at
// that size, or an unauthenticated flood can evict every live session.
func TestRateLimiterBoundsKeySize(t *testing.T) {
	ctx := context.Background()
	rdb := testutil.Redis(t)
	limiter := httpx.NewRateLimiter(rdb, nil)

	huge := strings.Repeat("a", 900_000) + "@example.com"
	if _, _, err := limiter.Allow(ctx, "login:"+huge, 5, time.Hour); err != nil {
		t.Fatalf("Allow: %v", err)
	}

	keys, err := rdb.Keys(ctx, "*").Result()
	if err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("got %d keys, want 1", len(keys))
	}
	if len(keys[0]) > 128 {
		t.Errorf("key is %d bytes, want at most 128: a caller must not choose how much Redis to spend", len(keys[0]))
	}
}

// Two different long keys must still be two different buckets.
func TestRateLimiterKeepsDistinctKeysApart(t *testing.T) {
	ctx := context.Background()
	limiter := httpx.NewRateLimiter(testutil.Redis(t), nil)

	for i := 0; i < 3; i++ {
		if ok, _, _ := limiter.Allow(ctx, "login:ann@example.com", 3, time.Hour); !ok {
			t.Fatalf("attempt %d on the first key was denied", i+1)
		}
	}
	ok, _, err := limiter.Allow(ctx, "login:ben@example.com", 3, time.Hour)
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if !ok {
		t.Error("a different key shares a bucket with the exhausted one")
	}
}
