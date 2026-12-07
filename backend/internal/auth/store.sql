-- name: SetContact :exec
INSERT INTO contacts (account_id, mobile_enc, mobile_bidx, key_id) VALUES ($1, $2, $3, $4)
ON CONFLICT (account_id) DO UPDATE SET mobile_enc = excluded.mobile_enc, mobile_bidx = excluded.mobile_bidx, key_id = excluded.key_id;

-- name: SetCredentials :exec
INSERT INTO credentials (account_id, password_hash, must_change) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE SET password_hash = excluded.password_hash, must_change = excluded.must_change, changed_at = now();

-- name: Mobile :one
SELECT mobile_enc, key_id FROM contacts WHERE account_id = $1;

-- name: LoginAccount :one
SELECT a.id, a.role, a.status, c.password_hash, c.must_change
FROM contacts ct JOIN accounts a ON a.id = ct.account_id JOIN credentials c ON c.account_id = a.id
WHERE ct.mobile_bidx = $1;

-- name: Rehash :exec
UPDATE credentials SET password_hash = $2 WHERE account_id = $1;

-- name: LockAccount :exec
-- Two sign-ins of one account take turns, so they can't both find "no live session".
SELECT id FROM accounts WHERE id = $1 FOR UPDATE;

-- name: Device :one
SELECT id FROM devices WHERE account_id = $1 AND token_hash = $2;

-- name: InsertDevice :one
INSERT INTO devices (account_id, token_hash, kind, label) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: TouchDevice :exec
UPDATE devices SET last_seen = now() WHERE id = $1;

-- name: LiveSessions :many
SELECT s.id, s.device_id, s.stage, host(s.ip)::text AS ip, s.created_at, d.kind, d.label
FROM sessions s JOIN devices d ON d.id = s.device_id
WHERE s.account_id = $1 AND s.revoked_at IS NULL AND s.expires_at > now();

-- name: InsertSession :exec
INSERT INTO sessions (account_id, device_id, token_hash, ip, remember, stage, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: Revoke :exec
UPDATE sessions SET revoked_at = now(), revoke_reason = $2 WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeDevice :exec
UPDATE sessions SET revoked_at = now(), revoke_reason = $3 WHERE account_id = $1 AND device_id = $2 AND revoked_at IS NULL;

-- name: AccountForSession :one
SELECT a.role, a.status, c.must_change FROM accounts a JOIN credentials c ON c.account_id = a.id WHERE a.id = $1;

-- name: RevokeAll :exec
UPDATE sessions SET revoked_at = now(), revoke_reason = $2 WHERE account_id = $1 AND revoked_at IS NULL;

-- name: SessionByToken :one
SELECT s.id, s.account_id, d.token_hash AS device_token, host(s.ip)::text AS ip, s.remember, s.stage, s.created_at,
       s.expires_at, s.revoked_at, s.revoke_reason, a.public_id, a.role, a.display_name,
       p.public_id AS parent_public_id, p.role AS parent_role, p.display_name AS parent_display_name,
       (t.confirmed_at IS NOT NULL)::boolean AS totp_enrolled
FROM sessions s
JOIN devices d ON d.id = s.device_id
JOIN accounts a ON a.id = s.account_id
LEFT JOIN accounts p ON p.id = a.parent_id
LEFT JOIN totp t ON t.account_id = s.account_id
WHERE s.token_hash = $1;

-- name: TOTP :one
SELECT secret_enc, key_id, confirmed_at FROM totp WHERE account_id = $1;

-- name: TOTPEnrolled :one
SELECT EXISTS (SELECT 1 FROM totp WHERE account_id = $1 AND confirmed_at IS NOT NULL);

-- name: SetTOTPSecret :execrows
-- A confirmed authenticator is never replaced here (a staff reset clears it first).
INSERT INTO totp (account_id, secret_enc, key_id) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE SET secret_enc = excluded.secret_enc, key_id = excluded.key_id, last_step = NULL
WHERE totp.confirmed_at IS NULL;

-- name: ConfirmTOTP :execrows
UPDATE totp SET confirmed_at = now(), last_step = $2 WHERE account_id = $1 AND confirmed_at IS NULL;

-- name: UseTOTPStep :execrows
-- A step is used once: the same code can't sign in twice, even from two requests at the same instant.
UPDATE totp SET last_step = $2
WHERE account_id = $1 AND confirmed_at IS NOT NULL AND (last_step IS NULL OR last_step < $2);

-- name: PromoteSession :exec
-- Signed in: the 12 hours start now; a password step keeps its short life.
UPDATE sessions SET stage = sqlc.arg(stage)::text,
    expires_at = CASE WHEN sqlc.arg(stage)::text = 'active' THEN now() + interval '12 hours' ELSE expires_at END
WHERE id = sqlc.arg(id)::bigint AND stage = 'totp';

-- name: PasswordHash :one
SELECT password_hash FROM credentials WHERE account_id = $1;

-- name: MustChange :one
SELECT must_change FROM credentials WHERE account_id = $1;

-- name: Slide :exec
UPDATE sessions SET last_seen_at = now(), expires_at = $2 WHERE id = $1;

-- name: SignInEvent :exec
INSERT INTO sign_in_events (ref, account_id, device_id, ip, result) VALUES ('SI-' || nextval('ref_si'), $1, $2, $3, $4);

-- name: InsertResetRequest :one
INSERT INTO password_reset_requests (ref, kind, mobile_bidx, account_id, status, handled_by, handled_at)
VALUES ('PW-' || nextval('ref_pw'), $1, $2, $3, $4, $5, $6)
RETURNING ref, created_at;

-- name: CloseQueuedResets :exec
UPDATE password_reset_requests SET status = 'done', handled_by = $2, handled_at = now()
WHERE account_id = $1 AND kind = 'request' AND status = 'queued';

-- name: QueuedResets :many
-- Not the owner's: only the owner reads the queue, and nobody can reset the owner from it.
SELECT r.ref, r.created_at, a.public_id, a.display_name, a.role
FROM password_reset_requests r JOIN accounts a ON a.id = r.account_id
WHERE r.status = 'queued' AND a.role <> 'owner' ORDER BY r.created_at;

-- name: AccountByPublicID :one
SELECT id, role FROM accounts WHERE public_id = $1;

-- name: SetPassword :exec
UPDATE credentials SET password_hash = $2, must_change = $3, changed_at = now() WHERE account_id = $1;

-- name: FinishPasswordStep :exec
UPDATE sessions SET stage = 'active',
    expires_at = now() + CASE WHEN remember THEN interval '30 days' ELSE interval '12 hours' END
WHERE id = $1 AND stage = 'password';

-- name: RevokePending :exec
-- A new sign-in replaces any unfinished one (password typed, TOTP or password change not done).
UPDATE sessions SET revoked_at = now(), revoke_reason = 'REPLACED' WHERE account_id = $1 AND stage <> 'active' AND revoked_at IS NULL;

-- name: ClearTOTP :exec
-- After a staff reset the account enrols a new authenticator (the old secret stays sealed until overwritten).
UPDATE totp SET confirmed_at = NULL, last_step = NULL WHERE account_id = $1;
