-- 0018 the weekly jackpot grows with stakes (player site refresh, piece B; spec 2026-12-05 § B; approved by the user
-- 2026-12-05). Each tier takes a share of every real-money casino stake in its week (parts per million of the stake;
-- 0 for weeks saved before), and keeps the amount it paid at the win (the starting amount plus that share). NULL paid
-- on a row won before 0018.
ALTER TABLE jackpot_drops
    ADD COLUMN stake_share_ppm integer NOT NULL DEFAULT 0 CHECK (stake_share_ppm BETWEEN 0 AND 100000),
    ADD COLUMN paid            bigint CHECK (paid >= 0),  -- millimes
    ADD CONSTRAINT jackpot_drops_paid CHECK (paid IS NULL OR won_at IS NOT NULL);

GRANT UPDATE (paid) ON jackpot_drops TO app;
