-- name: LastAggregated :one
-- The latest business day in report_daily ('0001-01-01' when it is empty).
SELECT coalesce(max(business_date), '0001-01-01')::date FROM report_daily;

-- name: Aggregate :exec
-- Recomputes report_daily for every player and Tunis business day with ledger entries in [start_at, end_at) (whole
-- days). Idempotent: a rerun writes the same sums, a late entry raises its day's. Top-ups, cash-outs at the desk
-- (counter cash-outs and codes), online deposits (on the day they're credited), online withdrawals (on the day
-- they're paid out, from the hold), cashback (on the day it's paid), debt repaid included, and play: stakes (from cash or
-- bonus) and wins (a give-back included, to cash or repaying debt) on the day they're played, of every product; a
-- jackpot prize is a win too (a house payout, so it lowers GGR).
INSERT INTO report_daily (account_id, business_date, top_ups, deposits, withdrawals, cash_outs, stakes, wins, ggr, cashback,
                          players_active)
SELECT wl.account_id, (e.created_at AT TIME ZONE 'Africa/Tunis')::date,
       coalesce(sum(e.amount) FILTER (WHERE t.kind = 'top_up' AND e.amount > 0), 0),
       coalesce(sum(e.amount) FILTER (WHERE t.kind = 'deposit' AND e.amount > 0), 0),
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'withdrawal_paid' AND e.amount < 0), 0),
       coalesce(-sum(e.amount) FILTER (WHERE e.amount < 0
           AND (t.kind = 'code_payout' OR t.kind = 'withdrawal' AND t.meta->>'channel' = 'counter')), 0),
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'stake'), 0),
       coalesce(sum(e.amount) FILTER (WHERE t.kind IN ('win', 'jackpot_win')), 0),
       coalesce(-sum(e.amount) FILTER (WHERE t.kind IN ('stake', 'win', 'jackpot_win')), 0),
       coalesce(sum(e.amount) FILTER (WHERE t.kind = 'cashback'), 0), 1
FROM ledger_entries e
JOIN ledger_txns t ON t.id = e.txn_id
JOIN wallets wl ON wl.id = e.wallet_id
JOIN accounts a ON a.id = wl.account_id AND a.role = 'player'
WHERE e.created_at >= sqlc.arg(start_at)::timestamptz AND e.created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, 2
ON CONFLICT (account_id, business_date) DO UPDATE
SET top_ups = EXCLUDED.top_ups, deposits = EXCLUDED.deposits, withdrawals = EXCLUDED.withdrawals, cash_outs = EXCLUDED.cash_outs,
    stakes = EXCLUDED.stakes, wins = EXCLUDED.wins, ggr = EXCLUDED.ggr, cashback = EXCLUDED.cashback, players_active = EXCLUDED.players_active;

-- name: Totals :one
-- report_daily summed over the players below actor_id, days [from_day, to_day].
SELECT coalesce(sum(r.top_ups), 0)::bigint AS top_ups, coalesce(sum(r.deposits), 0)::bigint AS deposits,
       coalesce(sum(r.withdrawals), 0)::bigint AS withdrawals, coalesce(sum(r.cash_outs), 0)::bigint AS cash_outs,
       coalesce(sum(r.stakes), 0)::bigint AS stakes, coalesce(sum(r.wins), 0)::bigint AS wins,
       coalesce(sum(r.ggr), 0)::bigint AS ggr, coalesce(sum(r.cashback), 0)::bigint AS cashback,
       count(DISTINCT r.account_id) FILTER (WHERE r.players_active > 0)::bigint AS players_active
FROM report_daily r JOIN accounts p ON p.id = r.account_id
WHERE p.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint]
  AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date;

-- name: TotalsByChild :many
-- The same, one row per account directly below actor_id (its subtree's players, or the player itself).
SELECT c.public_id, c.display_name,
       coalesce(sum(r.top_ups), 0)::bigint AS top_ups, coalesce(sum(r.deposits), 0)::bigint AS deposits,
       coalesce(sum(r.withdrawals), 0)::bigint AS withdrawals, coalesce(sum(r.cash_outs), 0)::bigint AS cash_outs,
       coalesce(sum(r.stakes), 0)::bigint AS stakes, coalesce(sum(r.wins), 0)::bigint AS wins,
       coalesce(sum(r.ggr), 0)::bigint AS ggr, coalesce(sum(r.cashback), 0)::bigint AS cashback,
       count(DISTINCT r.account_id) FILTER (WHERE r.players_active > 0)::bigint AS players_active
FROM accounts c
LEFT JOIN accounts p ON p.role = 'player' AND (p.id = c.id OR p.ancestors @> ARRAY[c.id])
LEFT JOIN report_daily r ON r.account_id = p.id AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
WHERE c.parent_id = sqlc.arg(actor_id)::bigint
GROUP BY c.id, c.public_id, c.display_name
ORDER BY c.public_id;

-- name: Counts :one
SELECT count(*) FILTER (WHERE role = 'super_admin')::bigint AS super_admins, count(*) FILTER (WHERE role = 'admin')::bigint AS admins,
       count(*) FILTER (WHERE role = 'player')::bigint AS players
FROM accounts WHERE ancestors @> ARRAY[sqlc.arg(actor_id)::bigint];

-- name: OwnBalance :one
SELECT balance FROM wallets WHERE account_id = $1 AND kind IN ('reserve', 'balance');

-- name: OpenRequests :one
SELECT count(*)::bigint FROM funds_requests WHERE to_id = $1 AND status = 'open';

-- name: TransfersByChild :many
-- Per account directly below actor_id, in [from_at, to_at): what it received (sends, request fills, opening funds),
-- what was taken back from it, what it sent on down; and its balance now.
SELECT c.public_id, c.display_name, w.balance,
       coalesce(sum(e.amount) FILTER (WHERE t.kind = 'transfer' AND e.amount > 0), 0)::bigint AS received,
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'take_back' AND e.amount < 0), 0)::bigint AS taken_back,
       coalesce(-sum(e.amount) FILTER (WHERE t.kind IN ('transfer', 'top_up') AND e.amount < 0), 0)::bigint AS sent_down
FROM accounts c
JOIN wallets w ON w.account_id = c.id AND w.kind = 'balance'
LEFT JOIN ledger_entries e ON e.wallet_id = w.id
     AND e.created_at >= sqlc.arg(from_at)::timestamptz AND e.created_at < sqlc.arg(to_at)::timestamptz
LEFT JOIN ledger_txns t ON t.id = e.txn_id
WHERE c.parent_id = sqlc.arg(actor_id)::bigint
GROUP BY c.id, c.public_id, c.display_name, w.balance
ORDER BY c.public_id;

-- name: CounterDays :many
-- A counter's players, per business day in [from_day, to_day], newest first.
SELECT r.business_date, sum(r.stakes)::bigint AS stakes, sum(r.wins)::bigint AS wins, sum(r.ggr)::bigint AS ggr,
       sum(r.top_ups)::bigint AS top_ups, sum(r.cash_outs)::bigint AS cash_outs,
       count(DISTINCT r.account_id) FILTER (WHERE r.players_active > 0)::bigint AS players_active
FROM report_daily r JOIN accounts p ON p.id = r.account_id
WHERE p.parent_id = sqlc.arg(actor_id)::bigint AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
GROUP BY r.business_date
ORDER BY r.business_date DESC;

-- name: Holdings :one
-- What the accounts below actor_id hold now: super admins' and admins' balances, players' cash, bonus and hold.
SELECT coalesce(sum(w.balance) FILTER (WHERE a.role = 'super_admin'), 0)::bigint AS super_admins,
       coalesce(sum(w.balance) FILTER (WHERE a.role = 'admin'), 0)::bigint AS admins,
       coalesce(sum(w.balance) FILTER (WHERE a.role = 'player' AND w.kind IN ('cash', 'bonus', 'hold')), 0)::bigint AS players
FROM wallets w JOIN accounts a ON a.id = w.account_id
WHERE a.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint];

-- name: CounterTransfers :one
-- A counter's float in [from_at, to_at): cash received from above (sends, request fills, opening funds), taken
-- back, topped up to players, and paid out at the desk (counter cash-outs and codes).
SELECT coalesce(sum(e.amount) FILTER (WHERE t.kind = 'transfer' AND e.amount > 0), 0)::bigint AS received,
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'take_back' AND e.amount < 0), 0)::bigint AS taken_back,
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'top_up' AND e.amount < 0), 0)::bigint AS top_ups,
       coalesce(sum(e.amount) FILTER (WHERE t.kind IN ('withdrawal', 'code_payout') AND e.amount > 0), 0)::bigint AS cash_outs
FROM wallets w
JOIN ledger_entries e ON e.wallet_id = w.id AND e.created_at >= sqlc.arg(from_at)::timestamptz AND e.created_at < sqlc.arg(to_at)::timestamptz
JOIN ledger_txns t ON t.id = e.txn_id
WHERE w.account_id = sqlc.arg(counter_id)::bigint AND w.kind = 'balance';

-- name: GamesEmpty :one
-- Whether report_daily_games has no row yet: the first run then fills it from the ledger's first day (piece 6).
SELECT NOT EXISTS (SELECT 1 FROM report_daily_games)::boolean;

-- name: AggregateGames :exec
-- Recomputes report_daily_games for every player, Tunis business day, product and game with play in
-- [start_at, end_at) (whole days), from ledger_txns.meta: stakes, wins (a jackpot prize included), ggr and rounds
-- (a casino round's debits count once; a sports bet is its stake). Idempotent like Aggregate.
INSERT INTO report_daily_games (account_id, business_date, product, game, stakes, wins, ggr, rounds)
SELECT wl.account_id, (e.created_at AT TIME ZONE 'Africa/Tunis')::date, t.meta ->> 'product', coalesce(t.meta ->> 'game', ''),
       coalesce(-sum(e.amount) FILTER (WHERE t.kind = 'stake'), 0),
       coalesce(sum(e.amount) FILTER (WHERE t.kind IN ('win', 'jackpot_win')), 0),
       -sum(e.amount),
       count(DISTINCT coalesce(t.meta ->> 'round', t.ref)) FILTER (WHERE t.kind = 'stake')
FROM ledger_entries e
JOIN ledger_txns t ON t.id = e.txn_id
JOIN wallets wl ON wl.id = e.wallet_id
JOIN accounts a ON a.id = wl.account_id AND a.role = 'player'
WHERE e.created_at >= sqlc.arg(start_at)::timestamptz AND e.created_at < sqlc.arg(end_at)::timestamptz
  AND t.kind IN ('stake', 'win', 'jackpot_win') AND t.meta ->> 'product' IN ('sports', 'casino', 'liveCasino', 'jackpot')
GROUP BY 1, 2, 3, 4
ON CONFLICT (account_id, business_date, product, game) DO UPDATE
SET stakes = EXCLUDED.stakes, wins = EXCLUDED.wins, ggr = EXCLUDED.ggr, rounds = EXCLUDED.rounds;

-- name: ProductTotals :many
-- report_daily_games by product, over the players below actor_id, days [from_day, to_day].
SELECT r.product, sum(r.stakes)::bigint AS stakes, sum(r.wins)::bigint AS wins, sum(r.ggr)::bigint AS ggr, sum(r.rounds)::bigint AS rounds
FROM report_daily_games r JOIN accounts p ON p.id = r.account_id
WHERE p.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint] AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
GROUP BY r.product;

-- name: GameTotals :many
-- The same by product and game (games only: sports and the jackpot have none), most staked first.
SELECT r.product, r.game, coalesce(max(g.title), r.game)::text AS title,
       sum(r.stakes)::bigint AS stakes, sum(r.wins)::bigint AS wins, sum(r.ggr)::bigint AS ggr, sum(r.rounds)::bigint AS rounds
FROM report_daily_games r JOIN accounts p ON p.id = r.account_id LEFT JOIN games g ON g.slug = r.game
WHERE p.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint] AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
  AND r.game <> ''
GROUP BY r.product, r.game
ORDER BY sum(r.stakes) DESC, r.game;

-- name: DailyTotals :many
-- report_daily per business day over the players below actor_id (the gaming report's trend).
SELECT r.business_date, sum(r.stakes)::bigint AS stakes, sum(r.wins)::bigint AS wins, sum(r.ggr)::bigint AS ggr
FROM report_daily r JOIN accounts p ON p.id = r.account_id
WHERE p.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint] AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
GROUP BY r.business_date
ORDER BY r.business_date;

-- name: GameTitle :one
SELECT title FROM games WHERE slug = sqlc.arg(slug)::text;

-- name: GameDays :many
-- One game's play per business day over the players below actor_id, newest first.
SELECT r.business_date, sum(r.stakes)::bigint AS stakes, sum(r.wins)::bigint AS wins, sum(r.ggr)::bigint AS ggr, sum(r.rounds)::bigint AS rounds
FROM report_daily_games r JOIN accounts p ON p.id = r.account_id
WHERE p.ancestors @> ARRAY[sqlc.arg(actor_id)::bigint] AND r.game = sqlc.arg(game)::text
  AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
GROUP BY r.business_date
ORDER BY r.business_date DESC;

-- name: GameByChild :many
-- One game's play per account directly below actor_id (its subtree's players, or the player itself).
SELECT c.public_id, c.display_name,
       coalesce(sum(r.stakes), 0)::bigint AS stakes, coalesce(sum(r.wins), 0)::bigint AS wins,
       coalesce(sum(r.ggr), 0)::bigint AS ggr, coalesce(sum(r.rounds), 0)::bigint AS rounds
FROM accounts c
LEFT JOIN accounts p ON p.role = 'player' AND (p.id = c.id OR p.ancestors @> ARRAY[c.id])
LEFT JOIN report_daily_games r ON r.account_id = p.id AND r.game = sqlc.arg(game)::text
     AND r.business_date BETWEEN sqlc.arg(from_day)::date AND sqlc.arg(to_day)::date
WHERE c.parent_id = sqlc.arg(actor_id)::bigint
GROUP BY c.id, c.public_id, c.display_name
ORDER BY c.public_id;
