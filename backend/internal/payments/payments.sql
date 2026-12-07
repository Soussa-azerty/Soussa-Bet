-- name: NewDepositRef :one
-- A deposit's reference, made before the provider is asked: the provider echoes it in its webhooks.
SELECT ('DP-' || nextval('ref_dp'))::text;

-- name: InsertPayment :one
INSERT INTO payments (ref, player_id, direction, method, provider, provider_ref, amount, status, redirect_url, hold_txn_id, promotion_id)
VALUES (sqlc.arg(ref), sqlc.arg(player_id), sqlc.arg(direction), sqlc.arg(method), sqlc.arg(provider), sqlc.narg(provider_ref),
        sqlc.arg(amount), sqlc.arg(status), sqlc.narg(redirect_url), sqlc.narg(hold_txn_id), sqlc.narg(promotion_id))
RETURNING id, created_at;

-- name: PlayerPayment :one
-- One of the player's own payments by reference.
SELECT ref, direction, method, amount, status, redirect_url, created_at, updated_at FROM payments
WHERE ref = $1 AND player_id = $2;

-- name: LockPayment :one
-- A payment by reference, locked: its webhooks, its payout's answer and the owner take turns. A webhook passes its
-- provider (another provider's payment isn't its business); the owner passes none.
SELECT id, ref, player_id, direction, method, provider, provider_ref, amount, status, flag, created_at, promotion_id FROM payments
WHERE ref = sqlc.arg(ref) AND (sqlc.narg(provider)::text IS NULL OR provider = sqlc.narg(provider))
FOR UPDATE;

-- name: EventSeen :one
SELECT EXISTS (SELECT 1 FROM payment_events WHERE provider = $1 AND event_id = $2);

-- name: InsertEvent :exec
INSERT INTO payment_events (provider, event_id, verified, payload, payment_id, outcome)
VALUES (sqlc.arg(provider), sqlc.narg(event_id), sqlc.arg(verified), sqlc.arg(payload), sqlc.narg(payment_id), sqlc.arg(outcome));

-- name: SetStatus :exec
-- A payment's progress: its status, the movement that closed it (none while open or for a failed deposit) and the
-- provider's reference when it only now gave one.
UPDATE payments
SET status = sqlc.arg(status), settle_txn_id = sqlc.narg(settle_txn_id),
    provider_ref = coalesce(provider_ref, sqlc.narg(provider_ref)), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: Flag :exec
UPDATE payments SET flag = $2, updated_at = now() WHERE id = $1;

-- name: GatewayWallet :one
-- The system wallet for money in transit with the provider: deposits credited draw on it, payouts fill it.
SELECT id FROM wallets WHERE account_id IS NULL AND kind = 'gateway';

-- name: DevPayment :one
-- One of the player's payments as the fake's hosted page shows it (dev only).
SELECT ref, direction, amount, status, provider_ref FROM payments WHERE ref = $1 AND provider = $2 AND player_id = $3;

-- name: Queue :many
-- The owner's queue (O15), oldest first: payouts left to us (manual), payouts the provider hasn't taken since
-- stale_before (unsent), and flagged payments.
SELECT p.ref, p.direction, p.method, p.amount, p.status, p.flag, p.created_at, a.public_id, a.display_name
FROM payments p JOIN accounts a ON a.id = p.player_id
WHERE p.status = 'manual' OR (p.status = 'unsent' AND p.created_at < sqlc.arg(stale_before)) OR p.flag IS NOT NULL
ORDER BY p.created_at, p.id
LIMIT 200;

-- name: LockPlayer :exec
-- The player's row before any wallet, as bets and casino calls take it: a credited deposit may grant a bonus.
SELECT account_id FROM players WHERE account_id = $1 FOR UPDATE;
