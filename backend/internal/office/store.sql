-- name: WalletID :one
-- An account's wallet of a kind; a NULL account finds the system wallet.
SELECT id FROM wallets WHERE account_id IS NOT DISTINCT FROM sqlc.narg(account_id)::bigint AND kind = sqlc.arg(kind);

-- name: Balance :one
SELECT balance FROM wallets WHERE id = $1;

-- name: OwnWallet :one
-- A staff member's own back-office wallet: the owner's reserve, or a super admin's or admin's balance.
SELECT w.id, a.public_id, w.balance FROM wallets w JOIN accounts a ON a.id = w.account_id
WHERE a.id = $1 AND w.kind IN ('reserve', 'balance');

-- name: Child :one
-- A direct child of parent_id by public ID, with the wallet money is sent to: a super admin's or admin's balance,
-- a player's cash. No row: not this parent's child.
SELECT a.id, a.public_id, w.id AS wallet_id FROM accounts a
JOIN wallets w ON w.account_id = a.id AND w.kind IN ('balance', 'cash')
WHERE a.public_id = $1 AND a.parent_id = sqlc.arg(parent_id)::bigint;

-- name: RecipientBelow :one
-- An account anywhere below actor_id by public ID, with the wallet money is sent to: a staff balance, a player's
-- cash. No row: not in the actor's subtree.
SELECT a.id, a.public_id, w.id AS wallet_id FROM accounts a
JOIN wallets w ON w.account_id = a.id AND w.kind IN ('balance', 'cash')
WHERE a.public_id = $1 AND a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint];

-- name: Recipients :many
-- The Send screen's search over the actor's subtree: public ID prefix or a piece of the name, case-insensitive and
-- literal (starts_with and strpos take no wildcards). Nearest level first.
SELECT a.public_id, a.display_name, a.role, a.status, w.balance FROM accounts a
JOIN wallets w ON w.account_id = a.id AND w.kind IN ('balance', 'cash')
WHERE a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint]
  AND (starts_with(upper(a.public_id), upper(sqlc.arg(q)::text)) OR strpos(lower(a.display_name), lower(sqlc.arg(q)::text)) > 0)
ORDER BY cardinality(a.ancestors), a.public_id
LIMIT 20;

-- name: Children :many
SELECT a.public_id, a.display_name, a.status, w.balance FROM accounts a
JOIN wallets w ON w.account_id = a.id AND w.kind = 'balance'
WHERE a.parent_id = sqlc.arg(parent_id)::bigint ORDER BY a.public_id;

-- name: OpenRequestsTo :many
SELECT r.ref, a.public_id AS from_id, a.display_name AS from_name, r.amount, r.note, r.created_at
FROM funds_requests r JOIN accounts a ON a.id = r.from_id
WHERE r.to_id = $1 AND r.status = 'open' ORDER BY r.created_at;

-- name: AskFunds :one
-- One open request per pair: asking again while one is open updates it (its number may skip one).
INSERT INTO funds_requests (ref, from_id, to_id, amount, note)
VALUES ('RQ-' || nextval('ref_rq'), $1, $2, $3, $4)
ON CONFLICT (from_id, to_id) WHERE status = 'open'
DO UPDATE SET amount = EXCLUDED.amount, note = EXCLUDED.note, created_at = now()
RETURNING ref;

-- name: LockRequest :one
-- A request addressed to to_id, locked until its answer commits.
SELECT r.id, r.status, r.amount, r.from_id, a.public_id AS from_public_id FROM funds_requests r
JOIN accounts a ON a.id = r.from_id
WHERE r.ref = $1 AND r.to_id = sqlc.arg(to_id) FOR UPDATE OF r;

-- name: DecideRequest :exec
UPDATE funds_requests SET status = $2, decided_at = now(), decided_by = $3, txn_id = $4 WHERE id = $1;

-- name: InsertProfile :exec
INSERT INTO account_profiles (account_id, governorate, manager_name, shop_address, region)
VALUES ($1, sqlc.narg(governorate), sqlc.narg(manager_name), sqlc.narg(shop_address), sqlc.narg(region));

-- name: SetContactDetails :exec
-- A player's sealed email (optional) and date of birth, next to the mobile auth.SetLogin wrote.
UPDATE contacts SET email_enc = $2, dob_enc = $3 WHERE account_id = $1;

-- name: Network :many
-- Super admins and admins at or below actor_id, with their balance and how many players each has directly.
SELECT a.public_id, a.display_name, a.role, a.status, p.public_id AS parent_public_id, w.balance,
       (SELECT count(*) FROM accounts c WHERE c.parent_id = a.id AND c.role = 'player')::bigint AS players
FROM accounts a
JOIN accounts p ON p.id = a.parent_id
JOIN wallets w ON w.account_id = a.id AND w.kind = 'balance'
WHERE a.role IN ('super_admin', 'admin')
  AND (a.id = sqlc.arg(actor_id)::bigint OR a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint])
ORDER BY a.public_id;

-- name: ListAccounts :many
-- Accounts strictly below actor_id, newest first, after the cursor (created_at, public_id). pattern is an ILIKE
-- pattern on the name or public ID; mobile_bidx finds a mobile by its blind index.
SELECT a.public_id, a.display_name, a.role, a.status, a.created_at,
       p.public_id AS parent_public_id, p.role AS parent_role, p.display_name AS parent_name,
       coalesce(s.label, '')::text AS device_label, coalesce(s.ip, '')::text AS device_ip,
       -- sqlc can't see these are nullable: no device is '', never signed in is the epoch.
       coalesce((SELECT max(x.created_at) FROM sessions x WHERE x.account_id = a.id AND x.stage = 'active'), 'epoch')::timestamptz AS last_sign_in
FROM accounts a
JOIN accounts p ON p.id = a.parent_id
LEFT JOIN LATERAL (
    SELECT d.label, host(x.ip)::text AS ip FROM sessions x JOIN devices d ON d.id = x.device_id
    WHERE x.account_id = a.id AND x.stage = 'active' AND x.revoked_at IS NULL AND x.expires_at > now()
    ORDER BY x.created_at DESC LIMIT 1
) s ON true
WHERE a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint]
  AND (sqlc.narg(public_id)::text IS NULL OR a.public_id = sqlc.narg(public_id)::text)
  AND (sqlc.narg(role)::text IS NULL OR a.role = sqlc.narg(role)::text)
  AND (sqlc.narg(status)::text IS NULL OR a.status = sqlc.narg(status)::text)
  AND (sqlc.narg(pattern)::text IS NULL OR a.display_name ILIKE sqlc.narg(pattern)::text OR a.public_id ILIKE sqlc.narg(pattern)::text
       OR EXISTS (SELECT 1 FROM contacts c WHERE c.account_id = a.id AND c.mobile_bidx = sqlc.narg(mobile_bidx)::bytea))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (a.created_at, a.public_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY a.created_at DESC, a.public_id DESC
LIMIT sqlc.arg(lim)::int;

-- name: Wallets :many
SELECT w.kind, w.balance FROM wallets w JOIN accounts a ON a.id = w.account_id WHERE a.public_id = $1 ORDER BY w.kind;

-- name: Below :one
-- An account strictly below actor_id, by public ID. No row: outside the actor's subtree (404).
SELECT id, role, status FROM accounts WHERE public_id = $1 AND ancestors @> ARRAY[sqlc.arg(actor_id)::bigint];

-- name: SetStatus :one
-- Pause or resume; a closed account stays closed (no row).
UPDATE accounts SET status = sqlc.arg(status)::text WHERE id = $1 AND status <> 'closed' RETURNING status;

-- name: LedgerRows :many
-- The actor's ledger, newest first: the money movements its scope sees (ledger_txn_scopes), and the funds
-- requests, password resets and refused sign-ins of its subtree. Each source is filtered and limited on its own,
-- so a page reads at most lim rows from each. types: reference chips (TX, TP, …); period [from_at, to_at);
-- pattern: ILIKE on the reference, the accounts' IDs and names and the note; after: the cursor (at, ref). ip: a
-- sign-in's address, for the caller to mask.
SELECT l.at, l.ref, l.type, l.kind, l.by_id, l.by_name, l.from_id, l.from_name, l.to_id, l.to_name, l.amount, l.note, l.status, l.ip
FROM (
    (SELECT t.created_at AS at, t.ref, left(t.ref, 2)::text AS type, t.kind,
            coalesce(ini.public_id, '')::text AS by_id, coalesce(ini.display_name, '')::text AS by_name,
            coalesce(fa.public_id, '')::text AS from_id, coalesce(fa.display_name, '')::text AS from_name,
            coalesce(ta.public_id, '')::text AS to_id, coalesce(ta.display_name, '')::text AS to_name,
            coalesce(m.amount, 0)::bigint AS amount, coalesce(t.meta ->> 'note', '')::text AS note, ''::text AS status,
            ''::text AS ip
     FROM ledger_txn_scopes s
     JOIN ledger_txns t ON t.id = s.txn_id
     LEFT JOIN accounts ini ON ini.id = t.initiator_id
     LEFT JOIN LATERAL (
         SELECT max(e.amount) AS amount,
                (array_agg(w.account_id ORDER BY e.amount))[1] AS from_account,
                (array_agg(w.account_id ORDER BY e.amount DESC))[1] AS to_account
         FROM ledger_entries e JOIN wallets w ON w.id = e.wallet_id
         WHERE e.txn_id = t.id AND e.created_at = t.created_at
     ) m ON true
     LEFT JOIN accounts fa ON fa.id = m.from_account
     LEFT JOIN accounts ta ON ta.id = m.to_account
     WHERE s.ancestor_account_id = sqlc.arg(actor_id)::bigint
       AND (sqlc.narg(types)::text[] IS NULL OR left(t.ref, 2) = ANY (sqlc.narg(types)::text[]))
       AND s.created_at >= sqlc.arg(from_at)::timestamptz AND s.created_at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(pattern)::text IS NULL OR t.ref ILIKE sqlc.narg(pattern)::text
            OR concat_ws(' ', ini.public_id, ini.display_name, fa.public_id, fa.display_name, ta.public_id, ta.display_name, t.meta ->> 'note') ILIKE sqlc.narg(pattern)::text)
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (s.created_at, t.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY s.created_at DESC, t.ref DESC
     LIMIT sqlc.arg(lim)::int)
    UNION ALL
    (SELECT r.created_at, r.ref, 'RQ', 'funds_request', fa.public_id, fa.display_name, fa.public_id, fa.display_name,
            ta.public_id, ta.display_name, r.amount, r.note, r.status, ''
     FROM funds_requests r
     JOIN accounts fa ON fa.id = r.from_id
     JOIN accounts ta ON ta.id = r.to_id
     WHERE (r.from_id = sqlc.arg(actor_id)::bigint OR r.to_id = sqlc.arg(actor_id)::bigint OR fa.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint])
       AND (sqlc.narg(types)::text[] IS NULL OR 'RQ' = ANY (sqlc.narg(types)::text[]))
       AND r.created_at >= sqlc.arg(from_at)::timestamptz AND r.created_at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(pattern)::text IS NULL
            OR concat_ws(' ', r.ref, fa.public_id, fa.display_name, ta.public_id, ta.display_name, r.note) ILIKE sqlc.narg(pattern)::text)
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (r.created_at, r.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY r.created_at DESC, r.ref DESC
     LIMIT sqlc.arg(lim)::int)
    UNION ALL
    (SELECT p.created_at, p.ref, 'PW', 'password_reset', coalesce(h.public_id, a.public_id, ''), coalesce(h.display_name, a.display_name, ''),
            '', '', coalesce(a.public_id, ''), coalesce(a.display_name, ''), 0, p.kind, p.status, ''
     FROM password_reset_requests p
     LEFT JOIN accounts a ON a.id = p.account_id
     LEFT JOIN accounts h ON h.id = p.handled_by
     WHERE (p.account_id = sqlc.arg(actor_id)::bigint OR a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint]
            OR (p.account_id IS NULL AND sqlc.arg(is_owner)::boolean))
       AND (sqlc.narg(types)::text[] IS NULL OR 'PW' = ANY (sqlc.narg(types)::text[]))
       AND p.created_at >= sqlc.arg(from_at)::timestamptz AND p.created_at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(pattern)::text IS NULL
            OR concat_ws(' ', p.ref, a.public_id, a.display_name, h.public_id, h.display_name) ILIKE sqlc.narg(pattern)::text)
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (p.created_at, p.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY p.created_at DESC, p.ref DESC
     LIMIT sqlc.arg(lim)::int)
    UNION ALL
    -- Sign-ins that were refused or blocked; ordinary sign-ins stay out of the ledger.
    (SELECT e.at, e.ref, 'SI', 'sign_in', a.public_id, a.display_name, '', '', a.public_id, a.display_name, 0,
            coalesce(d.label, ''), e.result, host(e.ip)
     FROM sign_in_events e
     JOIN accounts a ON a.id = e.account_id
     LEFT JOIN devices d ON d.id = e.device_id
     WHERE (e.account_id = sqlc.arg(actor_id)::bigint OR a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint])
       AND e.result NOT IN ('ok', 'totp_required', 'password_change_required')
       AND (sqlc.narg(types)::text[] IS NULL OR 'SI' = ANY (sqlc.narg(types)::text[]))
       AND e.at >= sqlc.arg(from_at)::timestamptz AND e.at < sqlc.arg(to_at)::timestamptz
       AND (sqlc.narg(pattern)::text IS NULL OR concat_ws(' ', e.ref, a.public_id, a.display_name, d.label) ILIKE sqlc.narg(pattern)::text)
       AND (sqlc.narg(after_at)::timestamptz IS NULL OR (e.at, e.ref) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_ref)::text))
     ORDER BY e.at DESC, e.ref DESC
     LIMIT sqlc.arg(lim)::int)
) l
ORDER BY l.at DESC, l.ref DESC
LIMIT sqlc.arg(lim)::int;
