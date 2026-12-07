// Package ratelimit is the app's own rate limiting (spec §10.4): fixed windows counted in PostgreSQL, so every
// api instance shares them. Keys: login:m:<blind index>, login:ip:<ip>, otp:m:…, otp:ip:…, reset:m:…,
// code:staff:<session ID>.
package ratelimit

import (
	"context"
	"fmt"
	"time"
)

// Allow counts one attempt for key in the current window and says whether it's within limit; when it isn't,
// retryAfter is the time left until the window ends (the Retry-After header).
func Allow(ctx context.Context, q DBTX, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error) {
	return allow(ctx, q, key, limit, window, time.Now())
}

func allow(ctx context.Context, q DBTX, key string, limit int, window time.Duration, now time.Time) (bool, time.Duration, error) {
	// With REDIS_URL the count lives in Redis (redis.go), outside q's transaction; every caller passes the pool.
	if ok, retry, done := countInRedis(ctx, key, limit, window, now); done {
		return ok, retry, nil
	}
	start := now.UTC().Truncate(window)
	n, err := New(q).Hit(ctx, HitParams{Key: key, WindowStart: start})
	if err != nil {
		return false, 0, fmt.Errorf("ratelimit: %w", err)
	}
	if int(n) <= limit {
		return true, 0, nil
	}
	return false, start.Add(window).Sub(now), nil
}

// Hit counts one attempt for key in the current window and returns the window's count so far (for answers that
// say how many tries are left).
func Hit(ctx context.Context, q DBTX, key string, window time.Duration) (int, error) {
	n, err := New(q).Hit(ctx, HitParams{Key: key, WindowStart: time.Now().UTC().Truncate(window)})
	if err != nil {
		return 0, fmt.Errorf("ratelimit: %w", err)
	}
	return int(n), nil
}

// Lock refuses key until until (LockedUntil reports it), whatever its counts.
func Lock(ctx context.Context, q DBTX, key string, until time.Time) error {
	if err := New(q).Lock(ctx, LockParams{Key: key, Until: until}); err != nil {
		return fmt.Errorf("ratelimit: lock: %w", err)
	}
	return nil
}

// LockedUntil is when key's lock ends, and whether it's locked at now.
func LockedUntil(ctx context.Context, q DBTX, key string, now time.Time) (time.Time, bool, error) {
	until, err := New(q).LockedUntil(ctx, LockedUntilParams{Key: key, Now: now})
	if err != nil {
		return time.Time{}, false, fmt.Errorf("ratelimit: lock: %w", err)
	}
	return until, until.After(now), nil // the epoch when there is no lock
}

// Sweep deletes windows that started before cutoff; the worker runs it daily.
func Sweep(ctx context.Context, q DBTX, cutoff time.Time) (int64, error) {
	n, err := New(q).Sweep(ctx, cutoff)
	if err != nil {
		return 0, fmt.Errorf("ratelimit: sweep: %w", err)
	}
	return n, nil
}
