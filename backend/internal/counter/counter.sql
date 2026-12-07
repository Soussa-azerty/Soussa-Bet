-- name: Float :one
-- The counter's float wallet, with the counter's public ID (refusals name it).
SELECT w.id, w.balance, a.public_id FROM wallets w JOIN accounts a ON a.id = w.account_id
WHERE w.account_id = sqlc.arg(account_id)::bigint AND w.kind = 'balance';

-- name: OwnPlayer :one
SELECT id, public_id, display_name FROM accounts WHERE public_id = sqlc.arg(public_id) AND parent_id = sqlc.arg(counter_id)::bigint AND role = 'player';

-- name: WalletBalance :one
SELECT balance FROM wallets WHERE id = sqlc.arg(id);

-- name: Latest :many
-- The counter's latest moves at the desk (top-ups, cash-outs, code payouts), newest first: the player each one
-- touched and the cash it moved through the drawer (+ in, − out: the opposite of the counter float's leg). A move
-- shares one created_at with its entries and scopes.
SELECT t.ref, t.kind, t.created_at, (-e.amount)::bigint AS drawer_amount, p.public_id, p.display_name
FROM ledger_txn_scopes s
JOIN ledger_txns t ON t.id = s.txn_id
JOIN ledger_entries e ON e.txn_id = t.id AND e.created_at = s.created_at
JOIN wallets fw ON fw.id = e.wallet_id AND fw.account_id = s.ancestor_account_id AND fw.kind = 'balance'
JOIN LATERAL (
    SELECT a.public_id, a.display_name FROM ledger_entries pe
    JOIN wallets pw ON pw.id = pe.wallet_id
    JOIN accounts a ON a.id = pw.account_id AND a.role = 'player'
    WHERE pe.txn_id = t.id AND pe.created_at = s.created_at
    LIMIT 1) p ON true
WHERE s.ancestor_account_id = sqlc.arg(counter_id) AND t.kind IN ('top_up', 'withdrawal', 'code_payout')
ORDER BY s.created_at DESC, s.txn_id DESC
LIMIT sqlc.arg(lim);

-- name: WaitingCodes :many
SELECT c.ref, c.amount, c.created_at, c.expires_at, p.public_id, p.display_name
FROM cashout_codes c JOIN accounts p ON p.id = c.player_id
WHERE c.counter_id = $1 AND c.status = 'waiting' AND c.expires_at > now()
ORDER BY c.created_at DESC;

-- name: Players :many
-- The counter's own players by name, with their wallets. pattern matches the name or public ID, mobile_bidx the
-- mobile (blind index); public_id picks one player.
SELECT a.id, a.public_id, a.display_name, a.status, c.mobile_enc, c.key_id,
       coalesce(sum(w.balance) FILTER (WHERE w.kind = 'cash'), 0)::bigint AS cash,
       coalesce(sum(w.balance) FILTER (WHERE w.kind = 'hold'), 0)::bigint AS hold,
       coalesce(sum(w.balance) FILTER (WHERE w.kind = 'debt'), 0)::bigint AS debt
FROM accounts a
LEFT JOIN contacts c ON c.account_id = a.id
JOIN wallets w ON w.account_id = a.id
WHERE a.parent_id = sqlc.arg(counter_id)::bigint AND a.role = 'player'
  AND (sqlc.narg(pattern)::text IS NULL OR a.display_name ILIKE sqlc.narg(pattern) OR a.public_id ILIKE sqlc.narg(pattern)
       OR c.mobile_bidx = sqlc.narg(mobile_bidx)::bytea)
  AND (sqlc.narg(public_id)::text IS NULL OR a.public_id = sqlc.narg(public_id))
GROUP BY a.id, c.mobile_enc, c.key_id
ORDER BY a.display_name, a.public_id
LIMIT 50;

-- name: CounterPlayers :many
-- The counter's players, newest first, after the cursor (created_at, public_id), with cash, last top-up and the
-- signed-in device. active_from/active_to keep those who staked in that span (a bet or a casino debit; the "today"
-- chip); on_break_only those on a break or self-excluded right now (the "onBreak" chip); pattern and mobile_bidx
-- as in Players.
SELECT a.id, a.public_id, a.display_name, a.created_at, c.mobile_enc, c.key_id, cw.balance AS cash,
       coalesce((SELECT s.created_at FROM ledger_txn_scopes s JOIN ledger_txns t ON t.id = s.txn_id
                 WHERE s.ancestor_account_id = a.id AND t.kind = 'top_up' ORDER BY s.created_at DESC LIMIT 1), 'epoch')::timestamptz AS last_top_up,
       coalesce(d.label, '')::text AS device_label, coalesce(d.ip, '')::text AS device_ip,
       EXISTS (SELECT 1 FROM sessions x WHERE x.account_id = a.id AND x.stage = 'active') AS signed_in,
       EXISTS (SELECT 1 FROM safer_settings ss WHERE ss.player_id = a.id AND (ss.break_until > now() OR ss.excluded_until > now())) AS on_break
FROM accounts a
JOIN wallets cw ON cw.account_id = a.id AND cw.kind = 'cash'
LEFT JOIN contacts c ON c.account_id = a.id
LEFT JOIN LATERAL (
    SELECT dv.label, host(x.ip)::text AS ip FROM sessions x JOIN devices dv ON dv.id = x.device_id
    WHERE x.account_id = a.id AND x.stage = 'active' AND x.revoked_at IS NULL AND x.expires_at > now()
    ORDER BY x.created_at DESC LIMIT 1) d ON true
WHERE a.parent_id = sqlc.arg(counter_id)::bigint AND a.role = 'player'
  AND (NOT sqlc.arg(on_break_only)::boolean OR EXISTS (SELECT 1 FROM safer_settings ss WHERE ss.player_id = a.id
       AND (ss.break_until > now() OR ss.excluded_until > now())))
  AND (sqlc.narg(active_from)::timestamptz IS NULL OR EXISTS (
       SELECT 1 FROM ledger_txn_scopes s JOIN ledger_txns t ON t.id = s.txn_id WHERE s.ancestor_account_id = a.id
         AND t.kind = 'stake' AND s.created_at >= sqlc.narg(active_from)::timestamptz AND s.created_at < sqlc.narg(active_to)::timestamptz))
  AND (sqlc.narg(pattern)::text IS NULL OR a.display_name ILIKE sqlc.narg(pattern) OR a.public_id ILIKE sqlc.narg(pattern)
       OR c.mobile_bidx = sqlc.narg(mobile_bidx)::bytea)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (a.created_at, a.public_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY a.created_at DESC, a.public_id DESC
LIMIT sqlc.arg(lim)::int;

-- name: CounterPlayerCounts :one
SELECT count(*)::bigint AS total,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM ledger_txn_scopes s JOIN ledger_txns t ON t.id = s.txn_id
            WHERE s.ancestor_account_id = a.id AND t.kind = 'stake' AND s.created_at >= sqlc.arg(active_from)::timestamptz AND s.created_at < sqlc.arg(active_to)::timestamptz))::bigint AS today,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM safer_settings ss WHERE ss.player_id = a.id
            AND (ss.break_until > now() OR ss.excluded_until > now())))::bigint AS on_break
FROM accounts a WHERE a.parent_id = sqlc.arg(counter_id)::bigint AND a.role = 'player';
