-- 0013 promotions and the bonus wallet (plan Task 12.1; spec §5.11, §5.10, §9). The plan names it 0011, which
-- casino_kinds took. Grants name each object (tables belong to the migrating login). Terms (amounts, wagering
-- multiple, expiry, minimum deposit) are settings placeholders until O12: these tables hold the mechanics only.

-- Bonus money moves under BN- references: a grant (promotions → bonus), a conversion (bonus → cash) and an expiry
-- or forfeit (bonus → promotions).
CREATE SEQUENCE ref_bn;

-- The offers on the Promotions page. key names the page's texts (EN/FR/AR) and its look, which stay in the
-- frontend; a new offer needs both. welcome: chosen at sign-up (players.welcome_offer = area), granted on the first
-- deposit. opt_in: the player joins it on the page. code: a bonus code typed on Deposit, stored upper-case. info:
-- shown only (cashback: M8 pays everyone, nothing to join).
CREATE TABLE promotions (
    id      bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key     text    NOT NULL UNIQUE CHECK (key ~ '^[a-z][A-Za-z0-9]*$'),
    area    text    NOT NULL CHECK (area IN ('sports', 'casino', 'live')),
    kind    text    NOT NULL CHECK (kind IN ('welcome', 'opt_in', 'code', 'info')),
    code    text    UNIQUE CHECK (code = upper(code)),
    enabled boolean NOT NULL DEFAULT true,
    rank    int     NOT NULL,  -- page order
    CONSTRAINT promotions_code CHECK ((kind = 'code') = (code IS NOT NULL)),
    CONSTRAINT promotions_welcome CHECK (kind <> 'welcome' OR area IN ('sports', 'casino'))
);
-- The page's offers today (Session 9's sample). An owner screen for offers and codes waits for O12.
INSERT INTO promotions (key, area, kind, rank) VALUES
    ('welcome', 'sports', 'welcome', 1),
    ('casinoWelcome', 'casino', 'welcome', 2),
    ('acca', 'sports', 'opt_in', 3),
    ('cashback', 'casino', 'info', 4),
    ('prizeDrops', 'live', 'opt_in', 5),
    ('superOdds', 'sports', 'opt_in', 6),
    ('friends', 'sports', 'opt_in', 7);

-- A player joined an opt_in offer; the key is what makes an opt-in count once (safer.Check runs first).
CREATE TABLE promo_opt_ins (
    player_id    bigint      NOT NULL REFERENCES accounts (id),
    promotion_id bigint      NOT NULL REFERENCES promotions (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, promotion_id)
);

-- Bonus money given to a player under an offer, with the terms it was given on (a later change of settings doesn't
-- move a running grant's target). (player, promotion) is unique, so a welcome offer, an opt-in or a code grants once
-- per player, however often a deposit webhook is retried. One active grant per player: the bonus wallet is one
-- pool, and it converts (wagering met: the whole bonus balance → cash) or expires (→ promotions) with that grant.
-- expires_at NULL never expires (until O12 sets a length).
CREATE TABLE bonus_grants (
    id                bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id         bigint      NOT NULL REFERENCES accounts (id),
    promotion_id      bigint      NOT NULL REFERENCES promotions (id),
    amount            bigint      NOT NULL CHECK (amount > 0),              -- millimes
    wagering_required bigint      NOT NULL CHECK (wagering_required >= 0),  -- millimes of stakes
    status            text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'converted', 'expired', 'forfeited')),
    expires_at        timestamptz,
    txn_id            bigint      NOT NULL UNIQUE REFERENCES ledger_txns (id),  -- the BN- grant
    close_txn_id      bigint      UNIQUE REFERENCES ledger_txns (id),           -- the BN- conversion or expiry, if money moved
    created_at        timestamptz NOT NULL DEFAULT now(),
    closed_at         timestamptz,
    UNIQUE (player_id, promotion_id),
    CONSTRAINT bonus_grants_closed CHECK ((status = 'active') = (closed_at IS NULL)),
    CONSTRAINT bonus_grants_close_txn CHECK (status <> 'active' OR close_txn_id IS NULL)
);
CREATE UNIQUE INDEX bonus_grants_one_active ON bonus_grants (player_id) WHERE status = 'active';
-- The expiry job: active grants by end time.
CREATE INDEX bonus_grants_expiry ON bonus_grants (expires_at) WHERE status = 'active' AND expires_at IS NOT NULL;

-- Wagering progress: one row per stake counted toward a grant, keyed by the stake's ledger transaction, so a retried
-- casino debit or a replayed bet can't count twice. Progress is the sum of amount. A stake given back (void bet,
-- casino rollback, cancelled round) deletes its row in the refund's transaction.
CREATE TABLE bonus_wagering (
    grant_id     bigint      NOT NULL REFERENCES bonus_grants (id),
    stake_txn_id bigint      NOT NULL REFERENCES ledger_txns (id),
    amount       bigint      NOT NULL CHECK (amount > 0),  -- millimes counted
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (grant_id, stake_txn_id)
);

-- A deposit's bonus code, checked when the deposit starts (so Deposit can show the error) and applied in the
-- transaction that credits it; a code no longer valid by then still credits the cash, without the bonus.
ALTER TABLE payments ADD COLUMN promotion_id bigint REFERENCES promotions (id);

GRANT USAGE ON SEQUENCE ref_bn TO app;
GRANT SELECT ON promotions TO app;
GRANT SELECT, INSERT ON promo_opt_ins TO app;
GRANT SELECT, INSERT ON bonus_grants TO app;
GRANT UPDATE (status, close_txn_id, closed_at) ON bonus_grants TO app;
GRANT SELECT, INSERT, DELETE ON bonus_wagering TO app;
