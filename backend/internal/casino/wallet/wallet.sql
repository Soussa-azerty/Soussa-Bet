-- A launch's token authenticates once (Task 10.4): unused, within its 5 minutes, for its own game at this
-- aggregator. It names the launch's player.
-- name: Authenticate :one
UPDATE game_launches l SET authenticated_at = @now::timestamptz
FROM games g, accounts a
WHERE l.token_hash = @token_hash AND l.authenticated_at IS NULL AND l.expires_at > @now::timestamptz
  AND g.id = l.game_id AND g.provider = @provider AND g.provider_game_id = @game_id AND a.id = l.player_id
RETURNING l.player_id, a.public_id, l.demo;

-- What the player can play with: cash and bonus.
-- name: Playable :one
SELECT coalesce(sum(balance), 0)::bigint FROM wallets WHERE account_id = @player_id::bigint AND kind IN ('cash', 'bonus');

-- The game session a wallet call's token opened (Task 10.5): an authenticated launch for this game at this
-- aggregator, with its player, the game's slug and kind (the posting's product), and whether it plays on play money.
-- name: Session :one
SELECT l.player_id, l.game_id, l.authenticated_at::timestamptz AS authenticated_at, g.slug, g.kind, l.demo
FROM game_launches l JOIN games g ON g.id = l.game_id
WHERE l.token_hash = @token_hash AND l.authenticated_at IS NOT NULL AND g.provider = @provider AND g.provider_game_id = @game_id;

-- One wallet call at a time per player, before any wallet is locked: a debit (cash, bonus, then house) and a credit
-- (debt, then house, cash) for the same player would otherwise lock in opposite orders and deadlock.
-- name: LockPlayer :exec
SELECT account_id FROM players WHERE account_id = @player_id FOR UPDATE;

-- name: StoredTxn :one
SELECT type, tombstone, player_id, round_id, amount, ref_txn_id, ledger_txn_id, balance_after
FROM casino_wallet_txns WHERE provider = @provider AND provider_txn_id = @txn_id;

-- name: InsertTxn :exec
INSERT INTO casino_wallet_txns (provider, provider_txn_id, type, tombstone, player_id, round_id, amount, ref_txn_id,
                                ledger_txn_id, balance_after)
VALUES (@provider, @txn_id, @type, @tombstone, sqlc.narg(player_id), sqlc.narg(round_id), @amount, sqlc.narg(ref_txn_id),
        sqlc.narg(ledger_txn_id), sqlc.narg(balance_after));

-- name: AddStake :exec
INSERT INTO game_rounds (provider, round_id, player_id, game_id, stake, win, status, created_at, updated_at)
VALUES (@provider, @round_id, @player_id, @game_id, @amount, 0, 'open', @now::timestamptz, @now::timestamptz)
ON CONFLICT (provider, round_id, player_id) DO UPDATE SET stake = game_rounds.stake + excluded.stake,
    status = CASE game_rounds.status WHEN 'cancelled' THEN 'open' ELSE game_rounds.status END, updated_at = excluded.updated_at;

-- name: LockRound :one
SELECT r.id, r.game_id, r.status, g.slug, g.kind
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.provider = @provider AND r.round_id = @round_id AND r.player_id = @player_id
FOR UPDATE OF r;

-- name: AddWin :exec
UPDATE game_rounds SET win = win + @amount, unpaid = unpaid + @unpaid, status = 'settled', updated_at = @now::timestamptz,
    cashed_out_centi = coalesce(sqlc.narg(cashed_out_centi), cashed_out_centi), crashed_centi = coalesce(sqlc.narg(crashed_centi), crashed_centi)
WHERE id = @id;

-- name: TakeBackStake :exec
UPDATE game_rounds SET stake = stake - @amount,
    status = CASE WHEN stake - @amount = 0 AND win = 0 THEN 'cancelled' ELSE status END, updated_at = @now::timestamptz
WHERE id = @id;

-- name: RolledBack :one
SELECT EXISTS (SELECT 1 FROM casino_wallet_txns
               WHERE provider = @provider AND ref_txn_id = @debit_txn_id AND type = 'rollback' AND ledger_txn_id IS NOT NULL);

-- name: HouseWallet :one
SELECT id FROM wallets WHERE kind = 'house' AND account_id IS NULL;

-- name: GameTitle :one
SELECT title FROM games WHERE provider = @provider AND provider_game_id = @game_id;

-- The ledger transactions of the player's stakes in a round that weren't given back: a win is split by what they
-- took from cash and from bonus (the user's M12 ruling).
-- name: RoundStakes :many
SELECT d.ledger_txn_id::bigint FROM casino_wallet_txns d
WHERE d.provider = @provider AND d.round_id = @round_id AND d.player_id = @player_id::bigint AND d.type = 'debit'
  AND d.ledger_txn_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM casino_wallet_txns r
                  WHERE r.provider = d.provider AND r.ref_txn_id = d.provider_txn_id AND r.type = 'rollback' AND r.ledger_txn_id IS NOT NULL);

-- Demo play (0015): a demo session's calls move only the player's play money for the Tunis day.
-- The day's play money, made at the full amount the first time it moves (INSERT only: no lock, no write if it's there).
-- name: OpenDemoWallet :exec
INSERT INTO demo_wallets (player_id, day, balance) VALUES (@player_id, @day, @daily) ON CONFLICT DO NOTHING;

-- Adds delta to the day's play money; no row when a stake (a negative delta) is more than the balance.
-- name: MoveDemo :one
UPDATE demo_wallets SET balance = balance + @delta::bigint
WHERE player_id = @player_id AND day = @day AND balance + @delta::bigint >= 0
RETURNING balance;

-- name: DemoStoredTxn :one
SELECT type, tombstone, player_id, round_id, amount, ref_txn_id, balance_after
FROM demo_wallet_txns WHERE provider = @provider AND provider_txn_id = @txn_id;

-- name: InsertDemoTxn :exec
INSERT INTO demo_wallet_txns (provider, provider_txn_id, type, tombstone, player_id, round_id, amount, ref_txn_id, balance_after)
VALUES (@provider, @txn_id, @type, @tombstone, sqlc.narg(player_id), sqlc.narg(round_id), @amount, sqlc.narg(ref_txn_id),
        sqlc.narg(balance_after));

-- A player's demo round: its stakes not given back, and the credits that settled it.
-- name: DemoRound :one
SELECT count(*) FILTER (WHERE d.type = 'debit' AND NOT EXISTS (
           SELECT 1 FROM demo_wallet_txns r WHERE r.provider = d.provider AND r.ref_txn_id = d.provider_txn_id
             AND r.type = 'rollback' AND r.amount > 0))::int AS stakes,
       count(*) FILTER (WHERE d.type = 'credit')::int AS credits
FROM demo_wallet_txns d WHERE d.provider = @provider AND d.round_id = @round_id AND d.player_id = @player_id::bigint;

-- name: DemoRolledBack :one
SELECT EXISTS (SELECT 1 FROM demo_wallet_txns WHERE provider = @provider AND ref_txn_id = @debit_txn_id
               AND type = 'rollback' AND amount > 0);
