-- 0006 counter (plan Task 6.1; spec §5.6, §5.7, §9). Grants name each object (tables belong to the migrating login).

-- Per counter (admin) and Tunis business day: cash taken in (top-ups) and paid out (counter cash-outs and codes);
-- in drawer = taken − paid. How far a cash-out may draw on it is checked by the posting query, not here, so the
-- drawer rule can change without a migration.
CREATE TABLE drawer_days (
    counter_id    bigint NOT NULL REFERENCES accounts (id),
    business_date date   NOT NULL,
    taken         bigint NOT NULL DEFAULT 0 CHECK (taken >= 0),  -- millimes
    paid          bigint NOT NULL DEFAULT 0 CHECK (paid >= 0),   -- millimes
    PRIMARY KEY (counter_id, business_date)
);

-- CC- codes a player asks for in the app and collects at their own counter. The amount sits in the player's hold
-- wallet (hold_txn_id, whose ref is the code's ref) until it's paid out, cancelled or expires (closed_txn_id).
-- Only an HMAC of the code is kept, keyed to the counter, so the counter's lookup finds only its own codes.
CREATE TABLE cashout_codes (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref           text        NOT NULL UNIQUE,
    player_id     bigint      NOT NULL REFERENCES accounts (id),
    counter_id    bigint      NOT NULL REFERENCES accounts (id),
    code_hmac     bytea       NOT NULL,
    amount        bigint      NOT NULL CHECK (amount > 0),  -- millimes
    status        text        NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'paid', 'cancelled', 'expired')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    sent_at       timestamptz NOT NULL DEFAULT now(),       -- the last SMS (a resend sends a new code)
    expires_at    timestamptz NOT NULL,
    hold_txn_id   bigint      NOT NULL REFERENCES ledger_txns (id),
    closed_at     timestamptz,
    closed_by     bigint      REFERENCES accounts (id),     -- the staff who paid, the player who cancelled; NULL on expiry
    closed_txn_id bigint      REFERENCES ledger_txns (id),
    CONSTRAINT cashout_codes_closed CHECK ((status = 'waiting') = (closed_at IS NULL))
);
CREATE UNIQUE INDEX cashout_codes_one_waiting ON cashout_codes (player_id) WHERE status = 'waiting';
CREATE UNIQUE INDEX cashout_codes_lookup ON cashout_codes (counter_id, code_hmac) WHERE status = 'waiting';
CREATE INDEX cashout_codes_expiry ON cashout_codes (expires_at) WHERE status = 'waiting';
CREATE INDEX cashout_codes_player ON cashout_codes (player_id, created_at);  -- the daily cash-out limit

-- A counter cash-out waiting for the SMS code the player got (otp_challenges holds the code's HMAC, bound to the
-- player, amount, counter and staff session). txn_id is the WD- once paid.
CREATE TABLE counter_cashout_challenges (
    challenge_id uuid        PRIMARY KEY REFERENCES otp_challenges (id),
    counter_id   bigint      NOT NULL REFERENCES accounts (id),
    player_id    bigint      NOT NULL REFERENCES accounts (id),
    amount       bigint      NOT NULL CHECK (amount > 0),  -- millimes
    session_id   bigint      NOT NULL REFERENCES sessions (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    txn_id       bigint      REFERENCES ledger_txns (id)
);

GRANT SELECT, INSERT, UPDATE ON drawer_days, cashout_codes, counter_cashout_challenges TO app;
