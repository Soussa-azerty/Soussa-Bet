package ratelimit

import (
	"context"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// shared is the Redis that Allow counts in when REDIS_URL is set (UseRedis at start-up); nil counts in PostgreSQL.
// Only Allow moves: Hit, Lock and LockedUntil run inside the callers' transactions (cash-out codes) and stay there.
var shared atomic.Pointer[redis.Client]

// UseRedis makes Allow count in c, shared by every api instance like the PostgreSQL buckets; nil goes back to
// PostgreSQL.
func UseRedis(c *redis.Client) { shared.Store(c) }

// redisTimeout bounds one count: past it, PostgreSQL counts instead, so a slow Redis never holds up a sign-in.
const redisTimeout = 250 * time.Millisecond

// allowRedis is allow's count in Redis: one INCR per window key, which expires a minute after its window ends.
func allowRedis(ctx context.Context, c *redis.Client, key string, limit int, window time.Duration, now time.Time) (bool, time.Duration, error) {
	start := now.UTC().Truncate(window)
	k := "rl:" + key + ":" + strconv.FormatInt(start.Unix(), 10)
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	var incr *redis.IntCmd
	_, err := c.TxPipelined(ctx, func(p redis.Pipeliner) error {
		incr = p.Incr(ctx, k)
		// Relative, not EXPIREAT: Redis's clock may differ from ours.
		p.Expire(ctx, k, start.Add(window+time.Minute).Sub(now))
		return nil
	})
	if err != nil {
		return false, 0, err
	}
	if int(incr.Val()) <= limit {
		return true, 0, nil
	}
	return false, start.Add(window).Sub(now), nil
}

// countInRedis tries Redis first; done reports whether it answered. A failure is logged and PostgreSQL counts
// instead: a limit never fails open because the cache is down.
func countInRedis(ctx context.Context, key string, limit int, window time.Duration, now time.Time) (allowed bool, retry time.Duration, done bool) {
	c := shared.Load()
	if c == nil {
		return false, 0, false
	}
	allowed, retry, err := allowRedis(ctx, c, key, limit, window, now)
	if err != nil {
		slog.Default().Warn("ratelimit: redis unavailable, counting in PostgreSQL", "error", err.Error())
		return false, 0, false
	}
	return allowed, retry, true
}
