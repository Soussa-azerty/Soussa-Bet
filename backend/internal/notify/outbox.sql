-- name: CountSince :one
SELECT count(*) FROM sms_messages WHERE mobile_bidx = $1 AND created_at >= $2;

-- name: Insert :exec
INSERT INTO sms_messages (mobile_enc, mobile_bidx, body_enc, key_id, template, lang) VALUES ($1, $2, $3, $4, $5, $6);

-- name: NextDue :one
-- SKIP LOCKED: several senders never pick the same message. Due by the caller's clock or the database's: a message
-- is queued at the database's now(), and a sender's clock may run behind it (another machine, a Docker VM).
SELECT id, mobile_enc, body_enc, key_id, attempts FROM sms_messages
WHERE status = 'queued' AND next_attempt_at <= greatest($1::timestamptz, now())
ORDER BY next_attempt_at, id LIMIT 1 FOR UPDATE SKIP LOCKED;

-- name: MarkSent :exec
UPDATE sms_messages SET status = 'sent', body_enc = NULL, provider_id = $2, sent_at = $3, attempts = attempts + 1
WHERE id = $1;

-- name: Retry :exec
UPDATE sms_messages SET attempts = $2, next_attempt_at = $3, last_error = $4 WHERE id = $1;

-- name: MarkDead :exec
UPDATE sms_messages SET status = 'dead', body_enc = NULL, attempts = $2, last_error = $3 WHERE id = $1;

-- name: ProviderFailing :one
-- A queued message that has failed three times or more: the provider is down (spec §11.6).
SELECT EXISTS (SELECT 1 FROM sms_messages WHERE status = 'queued' AND attempts >= 3);

-- name: PlayerLanguage :one
SELECT language FROM players WHERE account_id = $1;
