ALTER TABLE casino_wallet_txns DROP CONSTRAINT casino_wallet_txns_money,
    ADD CONSTRAINT casino_wallet_txns_money CHECK (tombstone OR ((ledger_txn_id IS NOT NULL) = (amount > 0)
        AND (type <> 'debit' OR amount > 0)));
ALTER TABLE bets DROP CONSTRAINT bets_unpaid, DROP COLUMN paid_month, DROP COLUMN unpaid;
ALTER TABLE game_rounds DROP COLUMN unpaid;
DROP TABLE monthly_payouts;
