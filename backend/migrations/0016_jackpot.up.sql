-- 0016 the weekly casino jackpot and the most-played row (casino extras, pieces 3 and 4; spec 2026-11-28 §3, §4;
-- approved by the user 2026-11-29). The owner saves a week (a total and the Minor share); saving draws each tier's
-- hidden drop moment within its 7 days. The first real-money casino stake at or after that moment wins the tier,
-- paid house → the player (ledger kind jackpot_win, GR-) in the stake's transaction. A tier unwon when its week ends
-- stays due.
CREATE TABLE jackpot_drops (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tier          text        NOT NULL CHECK (tier IN ('minor', 'major')),
    amount        bigint      NOT NULL CHECK (amount > 0),  -- millimes
    starts_at     timestamptz NOT NULL,
    ends_at       timestamptz NOT NULL,
    drop_at       timestamptz NOT NULL,                      -- secret: never answered, logged or shown
    set_by        bigint      NOT NULL REFERENCES accounts (id),
    won_by        bigint      REFERENCES accounts (id),
    game_id       bigint      REFERENCES games (id),
    won_at        timestamptz,
    ledger_txn_id bigint      UNIQUE REFERENCES ledger_txns (id),  -- set in the claim's transaction
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (starts_at, tier),
    CONSTRAINT jackpot_drops_week CHECK (starts_at < ends_at AND drop_at >= starts_at AND drop_at < ends_at),
    CONSTRAINT jackpot_drops_won CHECK ((won_at IS NULL) = (won_by IS NULL) AND (won_at IS NULL) = (game_id IS NULL)
                                        AND (won_at IS NOT NULL OR ledger_txn_id IS NULL))
);
-- The stake path's read: the earliest tier due and unwon.
CREATE INDEX jackpot_drops_due ON jackpot_drops (drop_at) WHERE won_at IS NULL;

-- The most-played row and the per-player RTP report read a recent period's rounds across players.
CREATE INDEX game_rounds_created ON game_rounds (created_at);

GRANT SELECT, INSERT ON jackpot_drops TO app;
GRANT UPDATE (won_by, game_id, won_at, ledger_txn_id) ON jackpot_drops TO app;
