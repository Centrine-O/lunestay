package httpx

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateLimiter counts attempts in fixed windows. A fixed window is coarse at
// the boundary, but it costs one INCR and cannot be gamed into unbounded
// memory the way a per-request sorted set can.
type RateLimiter struct {
	rdb *redis.Client
	now func() time.Time
}

// NewRateLimiter builds a limiter.
func NewRateLimiter(rdb *redis.Client, now func() time.Time) *RateLimiter {
	if now == nil {
		now = time.Now
	}
	return &RateLimiter{rdb: rdb, now: now}
}

// Allow records an attempt against key and reports whether it fits inside
// limit per window. When it does not, retryAfter says how long until the next
// window opens.
//
// The window start is part of the key, so expiry is a backstop rather than
// the mechanism — a clock the test controls gives deterministic results.
func (l *RateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error) {
	if limit <= 0 {
		return false, window, nil
	}

	now := l.now()
	windowStart := now.Truncate(window)
	// The key carries caller-supplied material - an email read from an
	// unvalidated request body - so it is hashed rather than stored. Without
	// this, a flood of megabyte addresses chooses how much memory to spend in
	// the Redis that also holds every live session.
	redisKey := fmt.Sprintf("rl:%x:%d", sha256.Sum256([]byte(key)), windowStart.Unix())

	pipe := l.rdb.TxPipeline()
	count := pipe.Incr(ctx, redisKey)
	// Only the first attempt in a window sets the expiry, so a flood cannot
	// keep pushing the window out.
	pipe.ExpireNX(ctx, redisKey, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, 0, fmt.Errorf("rate limit: %w", err)
	}

	if count.Val() > int64(limit) {
		remaining := windowStart.Add(window).Sub(now)
		if remaining <= 0 {
			remaining = time.Second
		}
		return false, remaining, nil
	}
	return true, 0, nil
}

// TooManyRequests writes the 429 a denied attempt earns, including the
// Retry-After header clients and crawlers honour.
func TooManyRequests(w http.ResponseWriter, r *http.Request, retryAfter time.Duration) {
	seconds := int(retryAfter.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	WriteError(w, r, Errorf(http.StatusTooManyRequests, "rate_limited",
		"Too many attempts. Please try again later."))
}
