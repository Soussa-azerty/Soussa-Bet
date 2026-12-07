-- name: Claim :execrows
-- While another transaction holds the same key this waits for it; once that one commits, nothing is inserted.
INSERT INTO idempotency_keys (actor_id, key, request_hash) VALUES ($1, $2, $3)
ON CONFLICT (actor_id, key) DO NOTHING;

-- name: Stored :one
SELECT request_hash, response_status, response_body FROM idempotency_keys
WHERE actor_id = $1 AND key = $2 FOR UPDATE;

-- name: Store :exec
UPDATE idempotency_keys SET response_status = $3, response_body = $4 WHERE actor_id = $1 AND key = $2;

-- name: Release :exec
DELETE FROM idempotency_keys WHERE actor_id = $1 AND key = $2;
