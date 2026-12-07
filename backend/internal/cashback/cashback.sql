-- name: DayTotals :many
-- One page of players (id order, after after_id) with no result for business_date yet: their stakes and wins in
-- [from_at, to_at) on the products given, counted on their cash and debt only (a win that repays debt is still a
-- win; bonus-funded stakes earn no cashback: the user's M12 ruling), and their withdrawals in [since, payout_at]:
-- online or counter withdrawals and cash-out code
-- requests, cancelled or not (spec §5.7, O8). Compute applies the window's exact edges.
SELECT p.account_id AS player_id, x.stakes, x.wins, y.withdrawals
FROM (SELECT pl.account_id FROM players pl
      WHERE pl.account_id > sqlc.arg(after_id)::bigint
        AND NOT EXISTS (SELECT 1 FROM cashback_results r
                        WHERE r.player_id = pl.account_id AND r.business_date = sqlc.arg(business_date)::date)
      ORDER BY pl.account_id
      LIMIT sqlc.arg(lim)::int) p
CROSS JOIN LATERAL (
    SELECT coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'stake'), 0)::bigint AS stakes,
           coalesce(sum(e.amount) FILTER (WHERE t.kind = 'win'), 0)::bigint AS wins
    FROM ledger_txn_scopes s
    JOIN ledger_txns t ON t.id = s.txn_id
    JOIN ledger_entries e ON e.txn_id = t.id AND e.created_at = s.created_at
    JOIN wallets w ON w.id = e.wallet_id
    WHERE s.ancestor_account_id = p.account_id
      AND s.created_at >= sqlc.arg(from_at)::timestamptz AND s.created_at < sqlc.arg(to_at)::timestamptz
      AND t.kind IN ('stake', 'win') AND t.meta ->> 'product' = ANY (sqlc.arg(products)::text[])
      AND w.account_id = p.account_id AND w.kind IN ('cash', 'debt')
) x
CROSS JOIN LATERAL (
    SELECT coalesce(array_agg(s.created_at), '{}')::timestamptz[] AS withdrawals
    FROM ledger_txn_scopes s
    JOIN ledger_txns t ON t.id = s.txn_id
    WHERE s.ancestor_account_id = p.account_id
      AND s.created_at >= sqlc.arg(since)::timestamptz AND s.created_at <= sqlc.arg(payout_at)::timestamptz
      AND t.kind IN ('withdrawal', 'code_request')
) y
ORDER BY p.account_id;

-- name: LastRun :one
-- The latest business day with a run ('0001-01-01' when there is none).
SELECT coalesce(max(business_date), '0001-01-01')::date FROM cashback_runs;

-- name: OpenRun :exec
-- Opens day business_date with the terms it will be paid with; a day already open keeps its own.
INSERT INTO cashback_runs (business_date, rate_bp, payout_at, products) VALUES ($1, $2, $3, $4)
ON CONFLICT (business_date) DO NOTHING;

-- name: RunningDays :many
SELECT business_date FROM cashback_runs WHERE status = 'running' ORDER BY business_date;

-- name: LockRun :one
-- Two runners of the same day take turns, one batch at a time.
SELECT status, rate_bp, payout_at, products FROM cashback_runs WHERE business_date = $1 FOR UPDATE;

-- name: CloseRun :exec
UPDATE cashback_runs SET status = 'done', finished_at = now() WHERE business_date = $1 AND status = 'running';

-- name: AddResult :exec
-- A paid result carries its transaction's reference; a skipped one takes the next CB- number.
INSERT INTO cashback_results (player_id, business_date, net_loss, amount, status, ref, txn_id)
VALUES ($1, $2, $3, $4, $5, coalesce(sqlc.narg(ref)::text, 'CB-' || nextval('ref_cb')), sqlc.narg(txn_id)::bigint);

-- name: PromotionsWallet :one
SELECT id FROM wallets WHERE account_id IS NULL AND kind = 'promotions';

-- name: PaidThrough :one
-- The payout time of the latest finished day (epoch when there is none).
SELECT coalesce(max(payout_at), 'epoch')::timestamptz FROM cashback_runs WHERE status = 'done';
