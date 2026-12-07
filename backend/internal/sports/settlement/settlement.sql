-- name: MarkSettled :one
-- The market takes the result's version only when it's newer than the one applied, so a repeated or older version
-- finds no row and changes nothing. The row stays locked until the money is posted: a bet being placed on the market
-- (FOR SHARE) is waited for, and one placed after sees it settled.
UPDATE markets SET settled_version = @version::bigint, updated_at = now()
WHERE provider = @provider AND provider_id = @market AND (settled_version IS NULL OR settled_version < @version::bigint)
RETURNING id;

-- name: RecordResult :exec
INSERT INTO settlement_events (market_id, version, outcomes) VALUES (@market_id, @version, @outcomes);

-- name: SetResults :exec
UPDATE outcomes o SET result = x.result
FROM (SELECT unnest(@provider_ids::text[]) AS provider_id, unnest(@results::text[]) AS result) x
WHERE o.market_id = @market_id AND o.provider_id = x.provider_id;

-- name: PlayersToSettle :many
SELECT DISTINCT b.player_id FROM bets b
JOIN bet_legs l ON l.bet_id = b.id
JOIN outcomes o ON o.id = l.outcome_id
WHERE o.market_id = @market_id AND b.status <> 'cashed_out'
ORDER BY b.player_id;

-- name: LockPlayers :exec
SELECT account_id FROM players WHERE account_id = ANY (@player_ids::bigint[]) ORDER BY account_id FOR UPDATE;

-- name: BetsToSettle :many
-- Read once the players are locked: a cash-out that committed meanwhile is left out.
SELECT b.id, b.ref, b.player_id, b.stake, b.paid, b.unpaid, b.paid_month, b.status, b.stake_txn_id FROM bets b
WHERE b.status <> 'cashed_out'
  AND b.id IN (SELECT l.bet_id FROM bet_legs l JOIN outcomes o ON o.id = l.outcome_id WHERE o.market_id = @market_id)
ORDER BY b.id
FOR UPDATE;

-- name: Legs :many
SELECT l.bet_id, l.odds_centi, o.result FROM bet_legs l
JOIN outcomes o ON o.id = l.outcome_id
WHERE l.bet_id = ANY (@bet_ids::bigint[]);

-- name: HouseWallet :one
SELECT id FROM wallets WHERE kind = 'house' AND account_id IS NULL;

-- name: SettleBet :exec
UPDATE bets SET status = @status::text, paid = @paid, unpaid = @unpaid, paid_month = @paid_month,
    settled_at = CASE WHEN @status::text = 'open' THEN NULL ELSE now() END, updated_at = now()
WHERE id = @id;
