-- name: LastCreated :one
SELECT created_at FROM otp_challenges WHERE purpose = $1 AND subject_id = $2 ORDER BY created_at DESC LIMIT 1;

-- name: Insert :one
INSERT INTO otp_challenges (purpose, subject_id, code_hmac, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: SubjectOf :one
SELECT subject_id FROM otp_challenges WHERE id = $1 AND purpose = $2;

-- name: Lock :one
SELECT code_hmac, attempts, expires_at, used_at FROM otp_challenges WHERE id = $1 FOR UPDATE;

-- name: CountAttempt :exec
UPDATE otp_challenges SET attempts = attempts + 1 WHERE id = $1;

-- name: MarkUsed :exec
UPDATE otp_challenges SET used_at = $2 WHERE id = $1;
