-- Monthly maximum winnings (spec 2026-12-05 § C): each player's gross payouts per Tunis calendar month, raised in each
-- payout's transaction after the player's row lock; capped at 100,000 TND in internal/maxwin.
CREATE TABLE monthly_payouts (
    player_id bigint NOT NULL REFERENCES accounts (id),
    month     date   NOT NULL CHECK (month = date_trunc('month', month)::date),  -- the month's 1st
    paid      bigint NOT NULL CHECK (paid >= 0),                                -- millimes
    PRIMARY KEY (player_id, month)
);
GRANT SELECT, INSERT ON monthly_payouts TO app;
GRANT UPDATE (paid) ON monthly_payouts TO app;

-- The part of a casino win not paid because of the monthly maximum (win is what was paid).
ALTER TABLE game_rounds ADD COLUMN unpaid bigint NOT NULL DEFAULT 0 CHECK (unpaid >= 0);
GRANT UPDATE (unpaid) ON game_rounds TO app;

-- A won bet's return not paid because of the monthly maximum, and the Tunis month its win was last paid in (a
-- resettlement that takes it back lowers that month).
ALTER TABLE bets
    ADD COLUMN unpaid     bigint NOT NULL DEFAULT 0 CHECK (unpaid >= 0),
    ADD COLUMN paid_month date,
    ADD CONSTRAINT bets_unpaid CHECK (paid + unpaid <= potential_return AND (status = 'won' OR unpaid = 0));
GRANT UPDATE (unpaid, paid_month) ON bets TO app;

-- A credit cut to nothing by the monthly maximum is stored with its amount but moves no money (0010's rule allowed
-- an amount only with a ledger transaction).
ALTER TABLE casino_wallet_txns DROP CONSTRAINT casino_wallet_txns_money,
    ADD CONSTRAINT casino_wallet_txns_money CHECK (tombstone OR (
        ((ledger_txn_id IS NOT NULL) = (amount > 0)
         OR (type = 'credit' AND amount > 0 AND ledger_txn_id IS NULL))  -- cut by the monthly maximum
        AND (type <> 'debit' OR amount > 0)));
