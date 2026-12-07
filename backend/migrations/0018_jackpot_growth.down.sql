-- Reverses 0018. Prizes already paid stay in the ledger.
REVOKE UPDATE (paid) ON jackpot_drops FROM app;
ALTER TABLE jackpot_drops DROP CONSTRAINT jackpot_drops_paid, DROP COLUMN paid, DROP COLUMN stake_share_ppm;
