-- 0015 demo play money (casino extras, piece 2): a signed-in player gets 100 TND of play money per Tunis day for
-- demo games, in place of 0014's 3 minutes per game. A demo launch is a launch token marked demo; the aggregator
-- sees a normal real-mode game, and its wallet calls for that token move only demo_wallets, never the ledger,
-- game_rounds or casino_wallet_txns (internal/casino/wallet/demo.go).
DROP TABLE demo_play_time;

ALTER TABLE game_launches ADD COLUMN demo boolean NOT NULL DEFAULT false;

-- A player's play money on a Tunis day. The row is made at 100 000 millimes (casino.DemoDaily, in the code) the
-- first time the day's balance moves; until then the day's balance is the full amount.
CREATE TABLE demo_wallets (
    player_id bigint NOT NULL REFERENCES accounts (id),
    day       date   NOT NULL,                       -- Tunis day
    balance   bigint NOT NULL CHECK (balance >= 0),  -- millimes of play money
    PRIMARY KEY (player_id, day)
);

-- Every demo wallet call that must be remembered, as casino_wallet_txns keeps the real ones: a retried transaction
-- ID answers its stored balance_after; a rollback that arrives before its debit leaves a tombstone under the debit's
-- ID. No ledger transaction: amount is the play money moved, and a rollback's amount is 0 when it gave nothing back.
CREATE TABLE demo_wallet_txns (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider        text        NOT NULL,
    provider_txn_id text        NOT NULL,
    type            text        NOT NULL CHECK (type IN ('debit', 'credit', 'rollback')),
    tombstone       boolean     NOT NULL DEFAULT false,
    player_id       bigint      REFERENCES accounts (id),
    round_id        text,
    amount          bigint      NOT NULL CHECK (amount >= 0),  -- millimes of play money
    ref_txn_id      text,                                      -- a rollback's debit
    balance_after   bigint,                                    -- the answer: the day's play money after it
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_txn_id),
    CONSTRAINT demo_wallet_txns_tombstone CHECK (NOT tombstone
        OR (type = 'debit' AND amount = 0 AND player_id IS NULL AND round_id IS NULL AND balance_after IS NULL)),
    CONSTRAINT demo_wallet_txns_player CHECK (tombstone OR type = 'rollback' OR (player_id IS NOT NULL AND round_id IS NOT NULL)),
    CONSTRAINT demo_wallet_txns_ref CHECK ((type = 'rollback') = (ref_txn_id IS NOT NULL)),
    CONSTRAINT demo_wallet_txns_debit CHECK (tombstone OR type <> 'debit' OR amount > 0)
);
-- A credit looks up its round's stakes; a debit is given back at most once.
CREATE INDEX demo_wallet_txns_round ON demo_wallet_txns (provider, round_id, player_id);
CREATE UNIQUE INDEX demo_wallet_txns_one_rollback ON demo_wallet_txns (provider, ref_txn_id)
    WHERE type = 'rollback' AND amount > 0;

GRANT SELECT, INSERT ON demo_wallets TO app;
GRANT UPDATE (balance) ON demo_wallets TO app;
GRANT SELECT, INSERT ON demo_wallet_txns TO app;
