-- name: WalletMismatches :many
-- Every wallet whose balance isn't the sum of all its entries.
-- shortcut: sums the whole ledger each run; at volume, start from the last clean run's per-wallet totals.
SELECT w.id, w.balance, coalesce(e.total, 0)::bigint AS entries
FROM wallets w
LEFT JOIN (SELECT wallet_id, sum(amount) AS total FROM ledger_entries GROUP BY wallet_id) e ON e.wallet_id = w.id
WHERE w.balance <> coalesce(e.total, 0)
ORDER BY w.id;

-- name: TxnImbalances :many
-- The day's transactions whose entries don't sum to zero.
SELECT txn_id, sum(amount)::bigint AS total FROM ledger_entries
WHERE created_at >= sqlc.arg(day_start)::timestamptz AND created_at < sqlc.arg(day_end)::timestamptz
GROUP BY txn_id HAVING sum(amount) <> 0
ORDER BY txn_id;

-- name: DayBreaks :many
-- Per wallet that moved during the day: the last balance before it plus the day's amounts must be its last balance
-- of the day. Entries order by (created_at, id), the order their wallet locks were taken in.
WITH moved AS (
    SELECT wallet_id, sum(amount)::bigint AS moves FROM ledger_entries
    WHERE created_at >= sqlc.arg(day_start)::timestamptz AND created_at < sqlc.arg(day_end)::timestamptz
    GROUP BY wallet_id
)
SELECT m.wallet_id, o.opening::bigint AS opening, m.moves, c.closing::bigint AS closing
FROM moved m
CROSS JOIN LATERAL (
    SELECT coalesce((SELECT e.balance_after FROM ledger_entries e
                     WHERE e.wallet_id = m.wallet_id AND e.created_at < sqlc.arg(day_start)::timestamptz
                     ORDER BY e.created_at DESC, e.id DESC LIMIT 1), 0) AS opening
) o
CROSS JOIN LATERAL (
    SELECT e.balance_after AS closing FROM ledger_entries e
    WHERE e.wallet_id = m.wallet_id
      AND e.created_at >= sqlc.arg(day_start)::timestamptz AND e.created_at < sqlc.arg(day_end)::timestamptz
    ORDER BY e.created_at DESC, e.id DESC LIMIT 1
) c
WHERE o.opening + m.moves <> c.closing
ORDER BY m.wallet_id;

-- name: RecordRun :exec
INSERT INTO reconciliation_runs (business_date, clean, report) VALUES ($1, $2, $3);
