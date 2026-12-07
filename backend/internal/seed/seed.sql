-- name: HasAccounts :one
SELECT EXISTS (SELECT 1 FROM accounts);

-- name: WalletID :one
-- An account's wallet of a kind; a NULL account finds the system wallet.
SELECT id FROM wallets WHERE account_id IS NOT DISTINCT FROM sqlc.narg(account_id)::bigint AND kind = sqlc.arg(kind);
