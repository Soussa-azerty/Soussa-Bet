-- 0012 sports and in-play (plan Task 11.2; spec §5.12, §9). The plan names it 0010, which M10's casino took (0011
-- is casino_kinds). Grants name each object (tables belong to the migrating login). Nothing here is ever deleted:
-- bets point at outcomes, and settled events stay for my bets and the reports.

-- The frontend's sport keys (football, basketball, tennis, …): the feed names them, ingestion adds a new one.
CREATE TABLE sports (
    key        text        PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A league or cup as the feed lists it. category is its country or region ('' for an international one: the
-- sports page shows "Tunisia · Ligue 1"). featured_rank is ours, not the feed's: the "Top leagues" chips, by rank
-- then name; NULL is not featured.
CREATE TABLE competitions (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider      text        NOT NULL,  -- the feed
    provider_id   text        NOT NULL,
    sport         text        NOT NULL REFERENCES sports (key),
    category      text        NOT NULL DEFAULT '',
    name          text        NOT NULL,
    featured_rank int         CHECK (featured_rank > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_id)
);

-- A match. status is the brief's three live states; the score is home then away, from kick-off on.
CREATE TABLE events (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider       text        NOT NULL,
    provider_id    text        NOT NULL,
    competition_id bigint      NOT NULL REFERENCES competitions (id),
    home           text        NOT NULL,
    away           text        NOT NULL,
    start_time     timestamptz NOT NULL,
    status         text        NOT NULL CHECK (status IN ('not_started', 'live', 'finished')),
    score_home     int         CHECK (score_home >= 0),
    score_away     int         CHECK (score_away >= 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_id),
    CONSTRAINT events_score CHECK ((status = 'not_started') = (score_home IS NULL) AND (score_home IS NULL) = (score_away IS NULL))
);
-- The sports page's lists: a competition's events by start time, and every live or upcoming event.
CREATE INDEX events_competition ON events (competition_id, start_time);
CREATE INDEX events_upcoming ON events (start_time) WHERE status <> 'finished';

-- A market of an event (1x2; total with specifiers '2.5'). provider_id is unique across the feed: a result names
-- only its market. settled_version is the latest result version applied (NULL until the first): settlement moves it
-- only upwards, in the same transaction as the money, so a repeated or older version changes nothing.
CREATE TABLE markets (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider        text        NOT NULL,
    provider_id     text        NOT NULL,
    event_id        bigint      NOT NULL REFERENCES events (id),
    type            text        NOT NULL,
    specifiers      text        NOT NULL DEFAULT '',
    status          text        NOT NULL CHECK (status IN ('open', 'suspended')),
    settled_version bigint      CHECK (settled_version > 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_id)
);
CREATE INDEX markets_event ON markets (event_id);

-- A market's outcome. result is the latest applied (NULL until the market's first result); a bet leg's state is its
-- outcome's result.
CREATE TABLE outcomes (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    market_id   bigint NOT NULL REFERENCES markets (id),
    provider_id text   NOT NULL,
    name        text   NOT NULL,
    result      text   CHECK (result IN ('won', 'lost', 'void')),
    UNIQUE (market_id, provider_id)
);

-- The price book's snapshot (spec §6.4): the ingestion worker upserts it every second, and an API instance loads it
-- at start before following the price bus. Odds are rounded down at ingest to hundredths (145 = 1.45); version only
-- goes up (the upsert keeps the higher), and a bet carries the version the player saw.
CREATE TABLE current_prices (
    outcome_id bigint      PRIMARY KEY REFERENCES outcomes (id),
    odds_centi int         NOT NULL CHECK (odds_centi BETWEEN 101 AND 100000),
    version    bigint      NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- A placed bet (BT- from ref_bt, 0002). potential_return = ⌊stake × Π placed odds⌋, within max payout when placed.
-- paid is what the bet has paid so far, net of resettlements (the next settlement posts newReturn − paid): 0 while
-- open or lost, the return when won, the stake when void, the cash-out value when cashed out; never above the
-- potential return. stake_txn_id is the stake's ledger transaction.
CREATE TABLE bets (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref              text        NOT NULL UNIQUE,
    player_id        bigint      NOT NULL REFERENCES accounts (id),
    mode             text        NOT NULL CHECK (mode IN ('single', 'multiple')),
    stake            bigint      NOT NULL CHECK (stake > 0),  -- millimes
    potential_return bigint      NOT NULL,                    -- millimes
    status           text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'won', 'lost', 'void', 'cashed_out')),
    paid             bigint      NOT NULL DEFAULT 0,          -- millimes
    stake_txn_id     bigint      NOT NULL UNIQUE REFERENCES ledger_txns (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    settled_at       timestamptz,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT bets_return CHECK (potential_return >= stake),
    CONSTRAINT bets_paid CHECK (paid >= 0 AND paid <= potential_return AND (status NOT IN ('open', 'lost') OR paid = 0)),
    CONSTRAINT bets_settled CHECK ((status = 'open') = (settled_at IS NULL))
);
-- My bets: a player's bets, newest first.
CREATE INDEX bets_player ON bets (player_id, created_at DESC);

-- A bet's selections at the odds and price version it was placed at (a single has one; a multiple one per event,
-- checked at placement). Never changed.
CREATE TABLE bet_legs (
    bet_id        bigint NOT NULL REFERENCES bets (id),
    outcome_id    bigint NOT NULL REFERENCES outcomes (id),
    odds_centi    int    NOT NULL CHECK (odds_centi BETWEEN 101 AND 100000),
    price_version bigint NOT NULL CHECK (price_version > 0),
    PRIMARY KEY (bet_id, outcome_id)
);
-- Settlement's fan-out: every bet with a leg on a settled market's outcomes (settled bets too: a correction
-- resettles them).
CREATE INDEX bet_legs_outcome ON bet_legs (outcome_id);

-- Every result settlement applied, as the feed sent it: once per (market, version).
CREATE TABLE settlement_events (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    market_id  bigint      NOT NULL REFERENCES markets (id),
    version    bigint      NOT NULL CHECK (version > 0),
    outcomes   jsonb       NOT NULL,  -- outcome provider ID → won, lost or void
    applied_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (market_id, version)
);

GRANT SELECT, INSERT ON sports TO app;
GRANT SELECT, INSERT ON competitions TO app;
GRANT UPDATE (category, name, featured_rank) ON competitions TO app;
GRANT SELECT, INSERT ON events TO app;
GRANT UPDATE (competition_id, home, away, start_time, status, score_home, score_away, updated_at) ON events TO app;
GRANT SELECT, INSERT ON markets TO app;
GRANT UPDATE (type, specifiers, status, settled_version, updated_at) ON markets TO app;
GRANT SELECT, INSERT ON outcomes TO app;
GRANT UPDATE (name, result) ON outcomes TO app;
GRANT SELECT, INSERT ON current_prices TO app;
GRANT UPDATE (odds_centi, version, updated_at) ON current_prices TO app;
GRANT SELECT, INSERT ON bets TO app;
GRANT UPDATE (status, paid, settled_at, updated_at) ON bets TO app;
GRANT SELECT, INSERT ON bet_legs TO app;
GRANT SELECT, INSERT ON settlement_events TO app;
