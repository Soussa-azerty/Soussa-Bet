-- name: Selections :many
-- The slip's outcomes with their markets and events. Their markets are taken FOR SHARE, in id order, before the
-- player's row: a settlement (which updates its market first) waits for a bet being placed on it, and a bet placed
-- after a settlement sees the market settled.
SELECT o.id AS outcome_id, m.event_id, m.status AS market_status, m.settled_version, e.status AS event_status, e.start_time
FROM outcomes o
JOIN markets m ON m.id = o.market_id
JOIN events e ON e.id = m.event_id
WHERE o.id = ANY (@outcome_ids::bigint[])
ORDER BY m.id
FOR SHARE OF m;

-- name: LockPlayer :exec
SELECT account_id FROM players WHERE account_id = @player_id FOR UPDATE;

-- name: HouseWallet :one
SELECT id FROM wallets WHERE kind = 'house' AND account_id IS NULL;

-- name: InsertBet :one
INSERT INTO bets (ref, player_id, mode, stake, potential_return, stake_txn_id)
VALUES (@ref, @player_id, @mode, @stake, @potential_return, @stake_txn_id)
RETURNING id, created_at;

-- name: InsertLegs :exec
INSERT INTO bet_legs (bet_id, outcome_id, odds_centi, price_version)
SELECT @bet_id::bigint, unnest(@outcome_ids::bigint[]), unnest(@odds::int[]), unnest(@versions::bigint[]);

-- name: MyBets :many
-- A player's bets, newest first, a page at a time: every bet, the open ones, or the settled ones (won, lost, void,
-- cashed out).
SELECT id, ref, mode, status, stake, potential_return, paid, unpaid, created_at, settled_at FROM bets
WHERE player_id = @player_id
  AND (@status::text = '' OR (@status::text = 'open') = (status = 'open'))
  AND (created_at, id) < (@before_at::timestamptz, @before_id::bigint)
ORDER BY created_at DESC, id DESC
LIMIT @page_size;

-- name: BetLegs :many
-- The bets' selections as the player's list shows them, with what cash-out needs: each outcome's result, and its
-- market's and event's state.
SELECT l.bet_id, l.outcome_id, l.odds_centi, l.price_version, o.name, o.result,
       m.id AS market_id, m.type, m.specifiers, m.status AS market_status, m.settled_version,
       e.id AS event_id, c.sport, e.home, e.away, e.start_time, e.status AS event_status, e.score_home, e.score_away
FROM bet_legs l
JOIN outcomes o ON o.id = l.outcome_id
JOIN markets m ON m.id = o.market_id
JOIN events e ON e.id = m.event_id
JOIN competitions c ON c.id = e.competition_id
WHERE l.bet_id = ANY (@bet_ids::bigint[])
ORDER BY l.bet_id, e.start_time, l.outcome_id;

-- name: BetByRef :one
SELECT id, stake, status, stake_txn_id FROM bets WHERE ref = @ref AND player_id = @player_id;

-- name: LockBetMarkets :many
-- A cash-out's first locks: every market its bet has a leg in, settled ones too (a correction to a leg that already
-- won waits for the cash-out, then finds it), FOR SHARE in id order as bets take theirs. None: not this player's bet.
SELECT m.id FROM markets m
WHERE m.id IN (SELECT o.market_id FROM bets b JOIN bet_legs l ON l.bet_id = b.id JOIN outcomes o ON o.id = l.outcome_id
               WHERE b.ref = @ref AND b.player_id = @player_id)
ORDER BY m.id
FOR SHARE;

-- name: LockBet :one
-- Taken after the player's row; a cash-out that got here second finds the bet no longer open.
SELECT id, stake, status, stake_txn_id FROM bets WHERE ref = @ref AND player_id = @player_id FOR UPDATE;

-- name: CashOut :exec
-- Settlement leaves a cashed-out bet alone, so the cash-out settles it itself.
UPDATE bets SET status = 'cashed_out', paid = @paid, paid_month = @paid_month, settled_at = now(), updated_at = now() WHERE id = @id;
