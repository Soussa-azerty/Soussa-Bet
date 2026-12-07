-- name: LockWallets :many
-- Always in id order, so two postings over the same wallets can't deadlock.
SELECT id, account_id, kind, balance, floor FROM wallets
WHERE id = ANY (sqlc.arg(ids)::bigint[]) ORDER BY id FOR UPDATE;

-- name: NextRef :one
SELECT nextval(sqlc.arg(seq)::text::regclass)::bigint;

-- name: InsertTxn :one
-- clock_timestamp(), not now(): taken after the wallet locks, so entries order by time the way the locks did.
INSERT INTO ledger_txns (ref, kind, initiator_id, meta, created_at)
VALUES ($1, $2, $3, $4, clock_timestamp())
RETURNING id, created_at;

-- name: InsertEntries :exec
-- Arrays of the same length unnested side by side in a SELECT list pair up row by row.
INSERT INTO ledger_entries (txn_id, wallet_id, amount, balance_after, created_at)
SELECT sqlc.arg(txn_id)::bigint, unnest(sqlc.arg(wallet_ids)::bigint[]), unnest(sqlc.arg(amounts)::bigint[]),
    unnest(sqlc.arg(balances_after)::bigint[]), sqlc.arg(created_at)::timestamptz;

-- name: SetBalances :exec
UPDATE wallets SET balance = n.balance
FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(balances)::bigint[]) AS balance) AS n
WHERE wallets.id = n.id;

-- name: InsertScopes :exec
-- One row for each touched account and each account above it.
INSERT INTO ledger_txn_scopes (ancestor_account_id, created_at, txn_id)
SELECT DISTINCT s.id, sqlc.arg(created_at)::timestamptz, sqlc.arg(txn_id)::bigint
FROM accounts a, unnest(a.ancestors || a.id) AS s (id)
WHERE a.id = ANY (sqlc.arg(account_ids)::bigint[]);

-- name: NotifyWallets :exec
-- Tells each account its wallets moved, once the posting commits: realtime's "wallet" event on topic wallet:<id>
-- (the payload realtime.Notify writes; ledger can't import realtime), which every API instance relays to that
-- account's live streams. The browser reloads the wallet on it.
SELECT pg_notify('realtime', json_build_object('t', 'wallet:' || a, 'e', 'wallet', 'd', json_build_object())::text)
FROM unnest(sqlc.arg(account_ids)::bigint[]) AS a;
