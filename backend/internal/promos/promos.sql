-- name: List :many
-- The Promotions page's offers in page order, with whether the player (0: nobody signed in) joined each.
SELECT p.id, p.key, p.area, p.kind, (o.player_id IS NOT NULL)::boolean AS opted_in
FROM promotions p
LEFT JOIN promo_opt_ins o ON o.promotion_id = p.id AND o.player_id = @player_id::bigint
WHERE p.enabled
ORDER BY p.rank, p.id;

-- name: Offer :one
SELECT id, key, area, kind, enabled FROM promotions WHERE id = @id;

-- name: OptIn :exec
INSERT INTO promo_opt_ins (player_id, promotion_id) VALUES (@player_id, @promotion_id) ON CONFLICT DO NOTHING;

-- name: LockPlayer :one
-- The player's row, before any wallet: one player's grants take turns (one active grant, the first deposit).
SELECT welcome_offer FROM players WHERE account_id = @player_id FOR UPDATE;

-- name: FirstDeposit :one
-- No online deposit credited yet (the one being credited is still pending).
SELECT NOT EXISTS (SELECT 1 FROM payments WHERE player_id = @player_id AND direction = 'deposit' AND status = 'succeeded');

-- name: WelcomeOffer :one
SELECT id, key FROM promotions WHERE kind = 'welcome' AND area = @area AND enabled;

-- name: CodeOffer :one
-- A bonus code the player can use now: an enabled code offer they haven't been granted, while they hold no active
-- grant.
SELECT p.id FROM promotions p
WHERE p.kind = 'code' AND p.enabled AND p.code = upper(@code::text)
  AND NOT EXISTS (SELECT 1 FROM bonus_grants g WHERE g.player_id = @player_id AND (g.promotion_id = p.id OR g.status = 'active'));

-- name: CanGrant :one
SELECT NOT EXISTS (SELECT 1 FROM bonus_grants
                   WHERE player_id = @player_id AND (promotion_id = @promotion_id OR status = 'active'));

-- name: PromotionsWallet :one
SELECT id FROM wallets WHERE account_id IS NULL AND kind = 'promotions';

-- name: InsertGrant :one
INSERT INTO bonus_grants (player_id, promotion_id, amount, wagering_required, txn_id)
VALUES (@player_id, @promotion_id, @amount, @wagering_required, @txn_id)
RETURNING id;

-- name: ActiveGrant :one
SELECT EXISTS (SELECT 1 FROM bonus_grants WHERE player_id = @player_id AND status = 'active');

-- name: CountStake :one
-- A stake counts toward the player's active grant once, when the grant is older than the stake (no row: no such grant,
-- or counted already).
INSERT INTO bonus_wagering (grant_id, stake_txn_id, amount)
SELECT id, @stake_txn_id, @amount FROM bonus_grants
WHERE player_id = @player_id AND status = 'active' AND created_at <= (SELECT created_at FROM ledger_txns WHERE id = @stake_txn_id)
ON CONFLICT DO NOTHING
RETURNING grant_id;

-- name: Progress :one
SELECT g.wagering_required, coalesce(sum(w.amount), 0)::bigint AS wagered
FROM bonus_grants g LEFT JOIN bonus_wagering w ON w.grant_id = g.id
WHERE g.id = @id
GROUP BY g.id;

-- name: Uncount :exec
-- Stakes given back stop counting toward an active grant; a closed grant keeps its history.
DELETE FROM bonus_wagering w USING bonus_grants g
WHERE g.id = w.grant_id AND g.status = 'active' AND w.stake_txn_id = ANY (@stake_txn_ids::bigint[]);

-- name: CloseGrant :exec
UPDATE bonus_grants SET status = @status, close_txn_id = sqlc.narg(close_txn_id), closed_at = now()
WHERE id = @id AND status = 'active';

-- name: StakeShare :one
-- What the player's stakes (their ledger transactions) took from cash and from bonus.
SELECT coalesce(-sum(e.amount) FILTER (WHERE w.kind = 'cash'), 0)::bigint AS cash,
       coalesce(-sum(e.amount) FILTER (WHERE w.kind = 'bonus'), 0)::bigint AS bonus
FROM ledger_entries e JOIN wallets w ON w.id = e.wallet_id
WHERE e.txn_id = ANY (@txn_ids::bigint[]) AND w.account_id = @player_id::bigint AND w.kind IN ('cash', 'bonus');
