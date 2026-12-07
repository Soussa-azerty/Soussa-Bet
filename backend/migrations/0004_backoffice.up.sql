-- 0004 back office (plan Task 5.1; spec §4, §5.2, §9). Grants name each object (tables belong to the migrating login).

-- RQ- rows: a level asks the level above for funds; the request shows on the parent's Send screen until it is
-- filled (one ledger transaction, txn_id) or declined. One open request per pair at a time.
CREATE TABLE funds_requests (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref        text        NOT NULL UNIQUE,
    from_id    bigint      NOT NULL REFERENCES accounts (id),  -- who asks
    to_id      bigint      NOT NULL REFERENCES accounts (id),  -- the parent asked
    amount     bigint      NOT NULL CHECK (amount > 0),        -- millimes
    note       text        NOT NULL DEFAULT '',
    status     text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'filled', 'declined')),
    created_at timestamptz NOT NULL DEFAULT now(),
    decided_at timestamptz,
    decided_by bigint      REFERENCES accounts (id),
    txn_id     bigint      REFERENCES ledger_txns (id),       -- the fill
    CONSTRAINT funds_requests_decided CHECK ((status = 'open') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX funds_requests_one_open ON funds_requests (from_id, to_id) WHERE status = 'open';
CREATE INDEX funds_requests_to ON funds_requests (to_id, status);

-- Counters (admins): the shop's public address and opening hours. The shop code is accounts.public_id (0142), the
-- governorate and manager name are already in account_profiles; players' addresses stay sealed in address_enc.
ALTER TABLE account_profiles ADD COLUMN shop_address text, ADD COLUMN opening_hours text;

-- Per account and Tunis business day, what reports read instead of summing the ledger on every request. The worker
-- upserts it (idempotent); amounts in millimes; players_active is a count.
CREATE TABLE report_daily (
    account_id     bigint NOT NULL REFERENCES accounts (id),
    business_date  date   NOT NULL,
    deposits       bigint NOT NULL DEFAULT 0,
    withdrawals    bigint NOT NULL DEFAULT 0,
    top_ups        bigint NOT NULL DEFAULT 0,
    cash_outs      bigint NOT NULL DEFAULT 0,
    stakes         bigint NOT NULL DEFAULT 0,
    wins           bigint NOT NULL DEFAULT 0,
    ggr            bigint NOT NULL DEFAULT 0,  -- stakes − wins
    cashback       bigint NOT NULL DEFAULT 0,
    players_active int    NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, business_date)
);
CREATE INDEX report_daily_date ON report_daily (business_date);

GRANT SELECT, INSERT, UPDATE ON funds_requests, report_daily TO app;
