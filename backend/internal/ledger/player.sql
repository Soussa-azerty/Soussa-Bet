-- name: PlayerWallets :many
SELECT id, kind FROM wallets
WHERE account_id = sqlc.arg(player_id)::bigint AND kind IN ('cash', 'bonus', 'hold', 'debt');

-- name: LockBalance :one
SELECT balance FROM wallets WHERE id = $1 FOR UPDATE;
