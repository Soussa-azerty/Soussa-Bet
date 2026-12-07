-- name: ParentForCreate :one
-- FOR SHARE: the parent can't be paused or closed while a child is being created under it.
SELECT role, status, ancestors FROM accounts WHERE id = $1 FOR SHARE;

-- name: NextPublicNumber :one
SELECT nextval(sqlc.arg(seq)::text::regclass)::bigint;

-- name: InsertAccount :one
INSERT INTO accounts (public_id, role, parent_id, ancestors, display_name, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, public_id, role, parent_id, ancestors, display_name, status;

-- name: InsertWallets :exec
-- Debt has no floor (it stays ≤ 0 by its own check); every other account wallet has floor 0.
INSERT INTO wallets (account_id, kind, floor)
SELECT sqlc.arg(account_id)::bigint, k, CASE WHEN k = 'debt' THEN NULL ELSE 0 END
FROM unnest(sqlc.arg(kinds)::text[]) AS k;

-- name: GetAccount :one
SELECT id, public_id, role, parent_id, ancestors, display_name, status FROM accounts WHERE id = $1;

-- name: InSubtree :one
SELECT EXISTS (
    SELECT 1 FROM accounts
    WHERE id = sqlc.arg(target_id)::bigint
      AND (id = sqlc.arg(actor_id)::bigint OR sqlc.arg(actor_id)::bigint = ANY (ancestors))
);

-- name: InsertPlayer :exec
-- Every player's choices, with the defaults (French, decimal odds, no offer); online sign-up then fills them in.
INSERT INTO players (account_id) VALUES ($1);
