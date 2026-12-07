-- 0008 cashback (plan Task 8.1; spec §5.9, §9). The plan names it 0007, which M7's player schema took. Grants name
-- each object (tables belong to the migrating login).

-- One run per Tunis business day D: the job opens it, pays every player, then marks it done. A run left 'running'
-- (a crash, a lost leader lock) is picked up again; the results below keep that from paying twice. The run keeps
-- the settings it opened with, so a resumed run pays the whole day at one rate, one window and one product list
-- even if the owner changed them meanwhile. Rate 0 (cashback off) still closes its day: nothing is owed later.
CREATE TABLE cashback_runs (
    business_date date        PRIMARY KEY,  -- D, Africa/Tunis; paid on D+1 at the payout time
    rate_bp       int         NOT NULL CHECK (rate_bp BETWEEN 0 AND 10000),
    payout_at     timestamptz NOT NULL,     -- D+1 at the payout time; the 24-hour withdrawal window ends here
    products      text[]      NOT NULL,     -- sports | casino | liveCasino | virtuals
    status        text        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done')),
    started_at    timestamptz NOT NULL DEFAULT now(),
    finished_at   timestamptz,
    CONSTRAINT cashback_runs_finished CHECK ((status = 'done') = (finished_at IS NOT NULL))
);

-- One row per player and day with a net loss worth paying: 'paid' points at its CB- ledger transaction; a
-- 'skipped_withdrawal' row ("Not paid · withdrawal within 24h", 0.000 TND) has a CB- reference of its own and
-- moves no money. Days with no net loss have no row. The app only adds rows: the key is what stops a rerun from
-- paying twice.
CREATE TABLE cashback_results (
    player_id     bigint      NOT NULL REFERENCES accounts (id),
    business_date date        NOT NULL,
    net_loss      bigint      NOT NULL CHECK (net_loss > 0),  -- stakes − wins on D, millimes
    amount        bigint      NOT NULL,                       -- paid, millimes (rounded down)
    status        text        NOT NULL CHECK (status IN ('paid', 'skipped_withdrawal')),
    ref           text        NOT NULL UNIQUE,                -- CB-: the transaction's ref when paid
    txn_id        bigint      REFERENCES ledger_txns (id),
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, business_date),
    CONSTRAINT cashback_results_paid CHECK (status <> 'paid' OR (amount > 0 AND txn_id IS NOT NULL)),
    CONSTRAINT cashback_results_skipped CHECK (status <> 'skipped_withdrawal' OR (amount = 0 AND txn_id IS NULL))
);

GRANT SELECT, INSERT, UPDATE ON cashback_runs TO app;
GRANT SELECT, INSERT ON cashback_results TO app;
