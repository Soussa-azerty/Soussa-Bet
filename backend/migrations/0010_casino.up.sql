-- 0010 casino, live casino and virtuals (plan Task 10.2; spec §5.13, §9, §10.5). The plan names it 0009, which M9's
-- payments took. Grants name each object (tables belong to the migrating login).

-- Casino money moves under GR- references (spec §5.2 has no casino prefix; rounds keep the aggregator's round ID).
CREATE SEQUENCE ref_gr;

-- The aggregator's catalog, synced every 15 minutes. A game the aggregator stops listing is disabled, never deleted
-- (rounds and favourites point at it). rtp_bp is the certified variant in force; the owner's choice is in settings
-- (rtp.overrides) and is pushed to the aggregator; rtp_editable turns false when the aggregator can't change it.
CREATE TABLE games (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider         text        NOT NULL,             -- the aggregator
    provider_game_id text        NOT NULL,
    slug             text        NOT NULL UNIQUE,
    title            text        NOT NULL,
    studio           text        NOT NULL,             -- the game's own provider, as the lobby's filter shows it
    kind             text        NOT NULL CHECK (kind IN ('slots', 'crash', 'table', 'jackpot', 'live', 'virtual')),
    category         text,                             -- live: roulette, blackjack, …; virtual: the sport
    badge            text        CHECK (badge IN ('hot', 'new', 'jackpot')),
    featured         boolean     NOT NULL DEFAULT false,
    rtp_variants     int[]       NOT NULL,             -- certified variants, basis points
    rtp_bp           int         NOT NULL,
    rtp_editable     boolean     NOT NULL DEFAULT true,
    min_millimes     bigint,                           -- a live table's stake limits
    max_millimes     bigint,
    enabled          boolean     NOT NULL DEFAULT true,
    synced_at        timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_game_id),
    CONSTRAINT games_rtp CHECK (cardinality(rtp_variants) > 0 AND rtp_bp = ANY (rtp_variants)
                                AND 0 < ALL (rtp_variants) AND 10000 >= ALL (rtp_variants)),
    CONSTRAINT games_limits CHECK ((kind = 'live') = (min_millimes IS NOT NULL AND max_millimes IS NOT NULL)
                                   AND (min_millimes IS NULL OR (min_millimes > 0 AND max_millimes > min_millimes))
                                   AND (kind = 'live' OR (min_millimes IS NULL AND max_millimes IS NULL)))
);

-- A real-money launch: the token (only its SHA-256 here) is the player's for that game. The aggregator
-- authenticates with it once, before expires_at (5 minutes); its wallet calls then carry it.
CREATE TABLE game_launches (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash       bytea       NOT NULL UNIQUE,
    player_id        bigint      NOT NULL REFERENCES accounts (id),
    game_id          bigint      NOT NULL REFERENCES games (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    expires_at       timestamptz NOT NULL,
    authenticated_at timestamptz
);

-- One player's part of an aggregator round (a live table's round is shared by its players): stake = debits not
-- rolled back, win = credits. open → settled (a credit came, 0 included) or cancelled (every debit rolled back).
CREATE TABLE game_rounds (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider         text        NOT NULL,
    round_id         text        NOT NULL,
    player_id        bigint      NOT NULL REFERENCES accounts (id),
    game_id          bigint      NOT NULL REFERENCES games (id),
    stake            bigint      NOT NULL CHECK (stake >= 0),  -- millimes
    win              bigint      NOT NULL CHECK (win >= 0),    -- millimes
    status           text        NOT NULL CHECK (status IN ('open', 'settled', 'cancelled')),
    cashed_out_centi int,                                      -- crash games: the multiplier cashed out at, ×100
    crashed_centi    int,                                      -- and the one it crashed at
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, round_id, player_id)
);
-- Game history: a player's rounds, newest first.
CREATE INDEX game_rounds_player ON game_rounds (player_id, created_at DESC);

-- Every wallet call that moved money or must be remembered, inserted once (spec §5.13): (provider, provider_txn_id)
-- makes a retried debit or credit return its stored answer. A rollback that arrives before its debit leaves a
-- tombstone (a debit row with no money) under the debit's ID, so the late debit is refused. A rollback that gave a
-- debit back points at it (ref_txn_id) with its own ledger transaction: at most one per debit.
CREATE TABLE casino_wallet_txns (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider        text        NOT NULL,
    provider_txn_id text        NOT NULL,
    type            text        NOT NULL CHECK (type IN ('debit', 'credit', 'rollback')),
    tombstone       boolean     NOT NULL DEFAULT false,
    player_id       bigint      REFERENCES accounts (id),
    round_id        text,
    amount          bigint      NOT NULL CHECK (amount >= 0),  -- millimes
    ref_txn_id      text,                                      -- a rollback's debit
    ledger_txn_id   bigint      UNIQUE REFERENCES ledger_txns (id),
    balance_after   bigint,                                    -- the answer: cash + bonus after it, millimes
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_txn_id),
    CONSTRAINT casino_wallet_txns_tombstone CHECK (NOT tombstone
        OR (type = 'debit' AND amount = 0 AND ledger_txn_id IS NULL AND player_id IS NULL AND round_id IS NULL AND balance_after IS NULL)),
    CONSTRAINT casino_wallet_txns_player CHECK (tombstone OR type = 'rollback' OR (player_id IS NOT NULL AND round_id IS NOT NULL)),
    CONSTRAINT casino_wallet_txns_ref CHECK ((type = 'rollback') = (ref_txn_id IS NOT NULL)),
    -- Money moved exactly when there was money to move: a debit always, a credit or rollback when not 0.
    CONSTRAINT casino_wallet_txns_money CHECK (tombstone OR ((ledger_txn_id IS NOT NULL) = (amount > 0)
                                                             AND (type <> 'debit' OR amount > 0)))
);
CREATE UNIQUE INDEX casino_wallet_txns_one_rollback ON casino_wallet_txns (provider, ref_txn_id)
    WHERE type = 'rollback' AND ledger_txn_id IS NOT NULL;

GRANT USAGE ON SEQUENCE ref_gr TO app;
GRANT SELECT, INSERT ON games TO app;
GRANT UPDATE (title, studio, kind, category, badge, featured, rtp_variants, rtp_bp, rtp_editable, min_millimes,
              max_millimes, enabled, synced_at) ON games TO app;
GRANT SELECT, INSERT ON game_launches TO app;
GRANT UPDATE (authenticated_at) ON game_launches TO app;
GRANT SELECT, INSERT ON game_rounds TO app;
GRANT UPDATE (stake, win, status, cashed_out_centi, crashed_centi, updated_at) ON game_rounds TO app;
GRANT SELECT, INSERT ON casino_wallet_txns TO app;
