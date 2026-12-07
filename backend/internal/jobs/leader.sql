-- name: AdvisoryLock :exec
-- A session lock: held until it's unlocked or the session ends; waits while another session holds it.
SELECT pg_advisory_lock($1);

-- name: SetIdleLimit :exec
-- This session only (the lock's): the server ends it after this long without a query, so a leader cut off the
-- network doesn't hold the lock until TCP gives up; the leader pings well within it.
SELECT set_config('idle_session_timeout', sqlc.arg(limit_ms)::text, false);
