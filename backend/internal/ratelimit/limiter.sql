-- name: Hit :one
-- One atomic step: concurrent requests each get their own count.
INSERT INTO rate_limit_buckets (key, window_start, count) VALUES ($1, $2, 1)
ON CONFLICT (key, window_start) DO UPDATE SET count = rate_limit_buckets.count + 1
RETURNING count;

-- name: Sweep :execrows
DELETE FROM rate_limit_buckets WHERE window_start < $1;

-- name: Lock :exec
-- A lock is a row of its own: key 'lock:' || key, window_start holding when the lock ends, so the daily Sweep
-- clears it once it's old.
INSERT INTO rate_limit_buckets (key, window_start, count) VALUES ('lock:' || sqlc.arg(key)::text, sqlc.arg(until), 0)
ON CONFLICT (key, window_start) DO NOTHING;

-- name: LockedUntil :one
SELECT coalesce(max(window_start), 'epoch')::timestamptz FROM rate_limit_buckets
WHERE key = 'lock:' || sqlc.arg(key)::text AND window_start > sqlc.arg(now);
