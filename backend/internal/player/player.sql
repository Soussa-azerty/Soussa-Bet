-- name: Counters :many
-- The counters open in a governorate, for sign-up's counter picker.
SELECT a.public_id, a.display_name, coalesce(p.shop_address, '')::text AS address, coalesce(p.opening_hours, '')::text AS opening_hours
FROM accounts a JOIN account_profiles p ON p.account_id = a.id
WHERE a.role = 'admin' AND a.status = 'active' AND p.governorate = $1
ORDER BY a.public_id;

-- name: SignupCounter :one
-- The counter a sign-up chose: open, and in the governorate the player gave.
SELECT a.id FROM accounts a JOIN account_profiles p ON p.account_id = a.id
WHERE a.public_id = $1 AND a.role = 'admin' AND a.status = 'active' AND p.governorate = $2;

-- name: MobileTaken :one
SELECT EXISTS (SELECT 1 FROM contacts WHERE mobile_bidx = $1);

-- name: InsertProfile :exec
-- A player's governorate and sealed address.
INSERT INTO account_profiles (account_id, governorate, address_enc, key_id) VALUES ($1, $2, $3, $4);

-- name: SignedUp :exec
-- An online sign-up's choices, on the players row accounts.Create made; the details it gave count as checked.
UPDATE players SET language = $2, marketing = $3, welcome_offer = $4, terms_accepted_at = $5, details_locked_at = $5
WHERE account_id = $1;

-- name: Me :one
-- What the player's account pages show: their sealed details (opened by the caller), choices and counter. A player
-- opened at the counter has no profile row (no governorate or address) and may have no email or date of birth.
SELECT a.public_id, a.display_name, c.mobile_enc, c.email_enc, c.dob_enc, c.key_id,
       p.governorate, p.address_enc, p.key_id AS address_key_id,
       pl.language, pl.odds_format, pl.marketing, pl.welcome_offer, pl.details_locked_at, pl.verified_at,
       co.public_id AS counter_id, co.display_name AS counter_name,
       coalesce(cp.shop_address, '')::text AS counter_address, coalesce(cp.opening_hours, '')::text AS counter_hours
FROM accounts a
JOIN contacts c ON c.account_id = a.id
JOIN players pl ON pl.account_id = a.id
JOIN accounts co ON co.id = a.parent_id
LEFT JOIN account_profiles p ON p.account_id = a.id
LEFT JOIN account_profiles cp ON cp.account_id = co.id
WHERE a.id = $1;

-- name: LockPlayer :exec
-- One profile change at a time per player.
SELECT account_id FROM players WHERE account_id = $1 FOR UPDATE;

-- name: SetContacts :exec
-- A new email: the mobile, email and date of birth sealed again together, under the current key.
UPDATE contacts SET mobile_enc = $2, email_enc = $3, dob_enc = $4, key_id = $5 WHERE account_id = $1;

-- name: SetAddress :exec
INSERT INTO account_profiles (account_id, address_enc, key_id) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE SET address_enc = excluded.address_enc, key_id = excluded.key_id;

-- name: SetChoices :exec
UPDATE players SET language = $2, odds_format = $3, marketing = $4 WHERE account_id = $1;

-- name: VerificationOf :one
-- The player's verification: details checked, all done, and their newest proof of address (if any).
SELECT pl.details_locked_at, pl.verified_at, coalesce(d.status, '')::text AS document_status, d.reason AS document_reason
FROM players pl
LEFT JOIN LATERAL (SELECT status, reason FROM verification_documents WHERE player_id = pl.account_id ORDER BY id DESC LIMIT 1) d ON true
WHERE pl.account_id = $1;

-- name: InsertDocument :exec
INSERT INTO verification_documents (player_id, object_key, content_type) VALUES ($1, $2, $3);

-- name: Checking :many
-- Uploads waiting for the check, oldest first.
SELECT id, player_id, object_key, content_type FROM verification_documents WHERE status = 'checking' ORDER BY id LIMIT 50;

-- name: ToReview :exec
UPDATE verification_documents SET status = 'in_review' WHERE id = $1 AND status = 'checking';

-- name: LockDocument :one
SELECT status, player_id FROM verification_documents WHERE id = $1 FOR UPDATE;

-- name: RejectDocument :exec
-- The check (no reviewer) or a reviewer refuses the file; reason is shown to the player.
UPDATE verification_documents SET status = 'rejected', reason = $2, reviewed_by = sqlc.narg(reviewed_by), reviewed_at = $3 WHERE id = $1;

-- name: Approve :exec
UPDATE verification_documents SET status = 'approved', reviewed_by = $2, reviewed_at = $3 WHERE id = $1;

-- name: Verified :exec
-- The reviewer saw the proof of address with the player's name: the details count as checked too.
UPDATE players SET verified_at = $2, details_locked_at = coalesce(details_locked_at, $2) WHERE account_id = $1;

-- name: Queue :many
-- shortcut: the first 200, oldest first; a cursor when the queue grows that long.
SELECT d.id, d.content_type, d.status, d.submitted_at, a.public_id, a.display_name, co.public_id AS counter_id
FROM verification_documents d JOIN accounts a ON a.id = d.player_id JOIN accounts co ON co.id = a.parent_id
WHERE d.status = $1 ORDER BY d.submitted_at, d.id LIMIT 200;

-- name: InsertNotification :exec
INSERT INTO notifications (player_id, topic, template, data) VALUES ($1, $2, $3, $4);

-- name: Balances :one
-- The player's wallets: cash, bonus, hold (behind a cash-out code or an online withdrawal) and debt (≤ 0).
SELECT coalesce(max(balance) FILTER (WHERE kind = 'cash'), 0)::bigint AS cash,
       coalesce(max(balance) FILTER (WHERE kind = 'bonus'), 0)::bigint AS bonus,
       coalesce(max(balance) FILTER (WHERE kind = 'hold'), 0)::bigint AS hold,
       coalesce(max(balance) FILTER (WHERE kind = 'debt'), 0)::bigint AS debt
FROM wallets WHERE account_id = $1;

-- name: Movements :many
-- The player's money movements, newest first: top-ups (TP), money sent from above (TX), deposits (DP), withdrawals (WD; an online one the request
-- only, its payout or release showing as the payment's status), cash-out codes (CC, the request only: its payout or
-- release shows as the code's status) and cashback (CB), paid or not paid (a day
-- skipped for a withdrawal within 24 hours: a cashback result with no transaction, not_paid). amount is what the
-- movement did to the player's cash, bonus and debt (a hold isn't theirs to spend). types: reference prefixes;
-- period [from_at, to_at); after: the cursor (at, ref).
SELECT * FROM (
    (SELECT t.created_at AS at, t.ref, left(t.ref, 2)::text AS type, coalesce(t.meta ->> 'channel', '')::text AS channel,
            coalesce(c.status, '')::text AS code_status, coalesce(py.status, '')::text AS payment_status,
            coalesce((SELECT sum(e.amount) FROM ledger_entries e JOIN wallets w ON w.id = e.wallet_id
                      WHERE e.txn_id = t.id AND e.created_at = t.created_at AND w.account_id = s.ancestor_account_id
                        AND w.kind IN ('cash', 'bonus', 'debt')), 0)::bigint AS amount,
            false AS not_paid
     FROM ledger_txn_scopes s
     JOIN ledger_txns t ON t.id = s.txn_id
     LEFT JOIN cashout_codes c ON c.hold_txn_id = t.id
     LEFT JOIN payments py ON py.hold_txn_id = t.id
     WHERE s.ancestor_account_id = sqlc.arg(player_id)::bigint
       AND left(t.ref, 2) = ANY (sqlc.arg(types)::text[])
       AND t.kind NOT IN ('code_payout', 'code_release', 'withdrawal_paid', 'withdrawal_release')
       AND s.created_at >= sqlc.arg(from_at)::timestamptz AND s.created_at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (s.created_at, t.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY s.created_at DESC, t.ref DESC
     LIMIT sqlc.arg(lim)::int)
    UNION ALL
    (SELECT r.created_at, r.ref, 'CB'::text, ''::text, ''::text, ''::text, 0::bigint, true
     FROM cashback_results r
     WHERE r.player_id = sqlc.arg(player_id)::bigint AND r.status = 'skipped_withdrawal'
       AND 'CB' = ANY (sqlc.arg(types)::text[])
       AND r.created_at >= sqlc.arg(from_at)::timestamptz AND r.created_at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (r.created_at, r.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY r.created_at DESC, r.ref DESC
     LIMIT sqlc.arg(lim)::int)
) m
ORDER BY m.at DESC, m.ref DESC
LIMIT sqlc.arg(lim)::int;

-- name: ThisSession :one
SELECT s.created_at, host(s.ip)::text AS ip, d.kind, d.label
FROM sessions s JOIN devices d ON d.id = s.device_id WHERE s.id = $1;

-- name: Activity :many
-- The Security page's recent activity: the account's sign-in attempts (SI-) and its sessions that ended (not those
-- the same device replaced by signing in again), newest
-- first.
SELECT * FROM (
    (SELECT e.at, e.ref, e.result, host(e.ip)::text AS ip, coalesce(d.kind, '')::text AS kind, coalesce(d.label, '')::text AS label
     FROM sign_in_events e LEFT JOIN devices d ON d.id = e.device_id
     WHERE e.account_id = $1 ORDER BY e.at DESC LIMIT 20)
    UNION ALL
    (SELECT s.revoked_at, '', 'ended:' || coalesce(s.revoke_reason, ''), host(s.ip)::text, d.kind, d.label
     FROM sessions s JOIN devices d ON d.id = s.device_id
     WHERE s.account_id = $1 AND s.revoked_at IS NOT NULL AND s.stage = 'active' AND s.revoke_reason IS DISTINCT FROM 'REPLACED'
     ORDER BY s.revoked_at DESC LIMIT 20)
) a ORDER BY at DESC LIMIT 20;

-- name: Notifications :many
-- The player's notifications, newest first, after the cursor (created_at, id).
SELECT id, topic, template, data, created_at, read_at FROM notifications
WHERE player_id = sqlc.arg(player_id)::bigint
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::bigint))
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(lim)::int;

-- name: Preferences :many
SELECT topic, channel, enabled FROM notification_prefs WHERE player_id = $1;

-- name: SetPreference :exec
INSERT INTO notification_prefs (player_id, topic, channel, enabled) VALUES ($1, $2, $3, $4)
ON CONFLICT (player_id, topic, channel) DO UPDATE SET enabled = excluded.enabled;

-- name: Favourites :many
SELECT slug FROM favourites WHERE player_id = $1 ORDER BY created_at DESC, slug;

-- name: AddFavourite :exec
INSERT INTO favourites (player_id, slug) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveFavourite :exec
DELETE FROM favourites WHERE player_id = $1 AND slug = $2;
