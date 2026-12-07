-- 0002 accounts and ledger (plan Task 3.1; spec §4, §5.2–§5.3, §9).
-- Money is integer millimes (bigint). The ledger is append-only for `app`: SELECT and INSERT, never UPDATE or DELETE.
-- Every grant names its objects: tables belong to whoever runs the migrations (soussabet_migrate on the servers), so
-- nothing relies on default privileges. The monthly partitions of ledger_entries are made by `soussabet migrate`
-- (db.Migrate), because `app` can't run DDL.

-- The account tree: owner → super admin → admin (a shop counter) → player.
CREATE TABLE accounts (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id    text        NOT NULL UNIQUE,                 -- OWNER, SA-01, 0142, P-104233
    role         text        NOT NULL CHECK (role IN ('owner', 'super_admin', 'admin', 'player')),
    parent_id    bigint      REFERENCES accounts (id),
    ancestors    bigint[]    NOT NULL DEFAULT '{}',           -- from the owner down; a player's is {owner, SA, admin}
    display_name text        NOT NULL CHECK (display_name <> ''),
    status       text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'closed')),
    created_by   bigint      REFERENCES accounts (id),        -- NULL for the owner
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- The ledger's visibility rule reads ancestors, so keep them consistent with the role and the parent.
    CONSTRAINT accounts_parent CHECK ((role = 'owner') = (parent_id IS NULL)),
    CONSTRAINT accounts_depth CHECK (cardinality(ancestors) =
        CASE role WHEN 'owner' THEN 0 WHEN 'super_admin' THEN 1 WHEN 'admin' THEN 2 ELSE 3 END),
    CONSTRAINT accounts_parent_last CHECK (parent_id IS NOT DISTINCT FROM ancestors[cardinality(ancestors)])
);
CREATE UNIQUE INDEX accounts_one_owner ON accounts (role) WHERE role = 'owner';
CREATE INDEX accounts_parent_id ON accounts (parent_id);

-- Public IDs per role, formatted in Go (SA-%02d, %04d, P-%06d).
CREATE SEQUENCE public_id_super_admin;
CREATE SEQUENCE public_id_admin;
CREATE SEQUENCE public_id_player START 100001;

-- Written from M4/M5 on (Create admin, sign-up). Sealed columns use the app keyring (Task 4.2); key_id names the key.
CREATE TABLE account_profiles (
    account_id   bigint PRIMARY KEY REFERENCES accounts (id),
    governorate  text,
    address_enc  bytea,
    key_id       text,
    manager_name text,  -- counters
    region       text   -- super admins
);

CREATE TABLE contacts (
    account_id  bigint PRIMARY KEY REFERENCES accounts (id),
    mobile_enc  bytea NOT NULL,
    mobile_bidx bytea NOT NULL UNIQUE,  -- blind index (HMAC of the +216 number): sign-in looks a mobile up without decrypting
    email_enc   bytea,
    dob_enc     bytea,
    key_id      text  NOT NULL
);

-- Wallets hold running balances. Back-office and player wallets can't go below their floor (0); debt stays ≤ 0;
-- the system wallets belong to no account and have no floor.
CREATE TABLE wallets (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint REFERENCES accounts (id),
    kind       text   NOT NULL CHECK (kind IN ('reserve', 'balance', 'cash', 'bonus', 'hold', 'debt',
                                               'mint', 'house', 'gateway', 'aggregator', 'promotions')),
    balance    bigint NOT NULL DEFAULT 0,
    floor      bigint,
    CONSTRAINT wallets_one_per_kind UNIQUE NULLS NOT DISTINCT (account_id, kind),
    CONSTRAINT wallets_system CHECK ((account_id IS NULL) = (kind IN ('mint', 'house', 'gateway', 'aggregator', 'promotions'))),
    CONSTRAINT wallets_floor_set CHECK ((floor IS NULL) = (kind IN ('mint', 'house', 'gateway', 'aggregator', 'promotions', 'debt'))),
    CONSTRAINT wallets_floor CHECK (floor IS NULL OR balance >= floor),
    CONSTRAINT wallets_debt_not_positive CHECK (kind <> 'debt' OR balance <= 0)
);
INSERT INTO wallets (kind) VALUES ('mint'), ('house'), ('gateway'), ('aggregator'), ('promotions');

-- One row per money movement; its entries sum to zero. created_at is taken once per movement, after the wallet
-- locks, and repeated on its entries and scopes.
CREATE TABLE ledger_txns (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref          text        NOT NULL UNIQUE,  -- prefix + number from the prefix's sequence: TX-90412
    kind         text        NOT NULL,
    initiator_id bigint      REFERENCES accounts (id),  -- NULL for system jobs
    meta         jsonb       NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL
);

CREATE TABLE ledger_entries (
    id            bigint GENERATED ALWAYS AS IDENTITY,
    txn_id        bigint      NOT NULL REFERENCES ledger_txns (id),
    wallet_id     bigint      NOT NULL REFERENCES wallets (id),
    amount        bigint      NOT NULL CHECK (amount <> 0),  -- + credit, − debit
    balance_after bigint      NOT NULL,
    created_at    timestamptz NOT NULL,
    PRIMARY KEY (id, created_at)  -- a partitioned table's keys must include the partition column
) PARTITION BY RANGE (created_at);
CREATE INDEX ledger_entries_wallet ON ledger_entries (wallet_id, created_at, id);
CREATE INDEX ledger_entries_txn ON ledger_entries (txn_id);

-- "Every level above sees it": one row per touched account and each of its ancestors.
CREATE TABLE ledger_txn_scopes (
    ancestor_account_id bigint      NOT NULL REFERENCES accounts (id),
    created_at          timestamptz NOT NULL,
    txn_id              bigint      NOT NULL REFERENCES ledger_txns (id),
    PRIMARY KEY (ancestor_account_id, created_at, txn_id)
);

CREATE SEQUENCE ref_tx;  -- transfers between back-office levels
CREATE SEQUENCE ref_tp;  -- counter top-ups
CREATE SEQUENCE ref_dp;  -- online deposits
CREATE SEQUENCE ref_wd;  -- withdrawals
CREATE SEQUENCE ref_cc;  -- cash-out codes
CREATE SEQUENCE ref_cb;  -- daily cashback
CREATE SEQUENCE ref_rq;  -- funds requests
CREATE SEQUENCE ref_pw;  -- password resets
CREATE SEQUENCE ref_si;  -- sign-in events
CREATE SEQUENCE ref_bt;  -- sports bets

-- Money endpoints replay the stored answer for a repeated Idempotency-Key. The row is written in the same
-- transaction as the money change; response_status stays NULL until that transaction has its answer.
CREATE TABLE idempotency_keys (
    actor_id        bigint      NOT NULL REFERENCES accounts (id),
    key             uuid        NOT NULL,
    request_hash    bytea       NOT NULL,  -- SHA-256 of method, path and body
    response_status int,
    response_body   bytea,                 -- the exact bytes sent, so a replay is identical
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (actor_id, key)
);

CREATE TABLE reconciliation_runs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_date date        NOT NULL,  -- Africa/Tunis
    clean         boolean     NOT NULL,
    report        jsonb       NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, UPDATE ON accounts, account_profiles, contacts, wallets TO app;
GRANT SELECT, INSERT ON ledger_txns, ledger_entries, ledger_txn_scopes, reconciliation_runs TO app;
GRANT SELECT, INSERT, UPDATE, DELETE ON idempotency_keys TO app;
GRANT USAGE ON SEQUENCE public_id_super_admin, public_id_admin, public_id_player,
    ref_tx, ref_tp, ref_dp, ref_wd, ref_cc, ref_cb, ref_rq, ref_pw, ref_si, ref_bt TO app;
