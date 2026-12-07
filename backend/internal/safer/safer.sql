-- name: Settings :one
SELECT loss_limit_period, loss_limit, pending_period, pending_limit, pending_from, reality_check_minutes, break_until, excluded_until
FROM safer_settings WHERE player_id = $1;

-- name: LockPlayer :exec
-- One change at a time per player (every player has a players row).
SELECT account_id FROM players WHERE account_id = $1 FOR UPDATE;

-- name: Save :exec
INSERT INTO safer_settings (player_id, loss_limit_period, loss_limit, pending_period, pending_limit, pending_from,
                            reality_check_minutes, break_until, excluded_until, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (player_id) DO UPDATE SET loss_limit_period = excluded.loss_limit_period, loss_limit = excluded.loss_limit,
    pending_period = excluded.pending_period, pending_limit = excluded.pending_limit, pending_from = excluded.pending_from,
    reality_check_minutes = excluded.reality_check_minutes, break_until = excluded.break_until,
    excluded_until = excluded.excluded_until, updated_at = excluded.updated_at;

-- name: NetLoss :one
-- Stakes − wins on the player's cash, bonus and debt in [from, to) (a negative loss is a net win). Stakes never touch
-- debt; a win repaying debt, or a resettlement taking a win back beyond the cash (booked as debt), still counts.
SELECT coalesce(-sum(e.amount), 0)::bigint
FROM ledger_entries e
JOIN wallets w ON w.id = e.wallet_id
JOIN ledger_txns t ON t.id = e.txn_id
WHERE w.account_id = $1 AND w.kind IN ('cash', 'bonus', 'debt') AND t.kind IN ('stake', 'win')
  AND e.created_at >= sqlc.arg(from_at) AND e.created_at < sqlc.arg(to_at);

-- name: SessionStart :one
SELECT created_at FROM sessions WHERE id = $1;
