-- name: AddTaken :exec
INSERT INTO drawer_days (counter_id, business_date, taken) VALUES ($1, $2, $3)
ON CONFLICT (counter_id, business_date) DO UPDATE SET taken = drawer_days.taken + EXCLUDED.taken;

-- name: AddPaid :execrows
-- Pays amount out of the day's drawer only while it holds that much (spec §5.6: in drawer = taken − paid, per
-- Tunis day). The row lock makes two payouts at once take turns; the second sees the first's paid.
UPDATE drawer_days SET paid = paid + sqlc.arg(amount)
WHERE counter_id = $1 AND business_date = $2 AND taken - paid >= sqlc.arg(amount);

-- name: Drawer :one
SELECT coalesce(max(taken), 0)::bigint AS taken, coalesce(max(paid), 0)::bigint AS paid
FROM drawer_days WHERE counter_id = $1 AND business_date = $2;

-- name: PlayerState :one
SELECT a.public_id, w.balance AS debt FROM accounts a JOIN wallets w ON w.account_id = a.id AND w.kind = 'debt'
WHERE a.id = sqlc.arg(player_id)::bigint;

-- name: CashedOut :one
-- What the player took out in [start_at, end_at): counter cash-outs, and codes still waiting or paid (a cancelled
-- or expired code gave its money back).
SELECT (coalesce((SELECT -sum(e.amount) FROM ledger_entries e JOIN ledger_txns t ON t.id = e.txn_id
                  WHERE e.wallet_id = sqlc.arg(cash_wallet)::bigint AND e.created_at >= sqlc.arg(start_at) AND e.created_at < sqlc.arg(end_at)
                    AND t.kind = 'withdrawal' AND t.meta->>'channel' = 'counter'), 0)
      + coalesce((SELECT sum(c.amount) FROM cashout_codes c
                  WHERE c.player_id = sqlc.arg(player_id)::bigint AND c.status IN ('waiting', 'paid')
                    AND c.created_at >= sqlc.arg(start_at) AND c.created_at < sqlc.arg(end_at)), 0))::bigint;

-- name: PlayerCounter :one
SELECT k.id FROM accounts p JOIN accounts k ON k.id = p.parent_id WHERE p.id = sqlc.arg(player_id)::bigint AND p.role = 'player';

-- name: HasWaitingCode :one
SELECT EXISTS (SELECT 1 FROM cashout_codes WHERE player_id = $1 AND status = 'waiting');

-- name: CodeTaken :one
SELECT EXISTS (SELECT 1 FROM cashout_codes WHERE counter_id = $1 AND code_hmac = $2 AND status = 'waiting');

-- name: InsertCode :exec
INSERT INTO cashout_codes (ref, player_id, counter_id, code_hmac, amount, sent_at, expires_at, hold_txn_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: LockCode :one
-- One code by reference, locked; player_id or counter_id, when given, must own it.
SELECT c.id, c.ref, c.player_id, c.counter_id, c.code_hmac, c.amount, c.status, c.created_at, c.sent_at, c.expires_at,
       p.public_id AS player_public_id, p.display_name AS player_name, k.public_id AS counter_public_id, k.display_name AS counter_name
FROM cashout_codes c JOIN accounts p ON p.id = c.player_id JOIN accounts k ON k.id = c.counter_id
WHERE c.ref = sqlc.arg(ref)
  AND (sqlc.narg(player_id)::bigint IS NULL OR c.player_id = sqlc.narg(player_id))
  AND (sqlc.narg(counter_id)::bigint IS NULL OR c.counter_id = sqlc.narg(counter_id))
FOR UPDATE OF c;

-- name: WaitingCode :one
-- A player's waiting code, or the waiting code typed at a counter (its HMAC).
SELECT c.id, c.ref, c.player_id, c.amount, c.created_at, c.expires_at,
       p.public_id AS player_public_id, p.display_name AS player_name, k.public_id AS counter_public_id, k.display_name AS counter_name
FROM cashout_codes c JOIN accounts p ON p.id = c.player_id JOIN accounts k ON k.id = c.counter_id
WHERE c.status = 'waiting'
  AND (c.player_id = sqlc.narg(player_id) OR (c.counter_id = sqlc.narg(counter_id) AND c.code_hmac = sqlc.narg(code_hmac)));

-- name: NewCode :exec
UPDATE cashout_codes SET code_hmac = $2, sent_at = $3 WHERE id = $1;

-- name: CloseCode :exec
UPDATE cashout_codes SET status = $2, closed_at = $3, closed_by = $4, closed_txn_id = $5 WHERE id = $1;

-- name: Expired :many
SELECT ref FROM cashout_codes WHERE status = 'waiting' AND expires_at <= $1 ORDER BY expires_at LIMIT 100;

-- name: Contact :one
SELECT mobile_enc, key_id FROM contacts WHERE account_id = $1;

-- name: CounterFloat :one
SELECT id FROM wallets WHERE account_id = sqlc.arg(counter_id)::bigint AND kind = 'balance';
