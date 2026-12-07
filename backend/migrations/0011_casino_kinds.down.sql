-- Reverses 0011: 'virtual' is a game kind again. The virtual games 0011 disabled stay disabled (the catalog sync
-- re-enables any game its aggregator lists).
ALTER TABLE games DROP CONSTRAINT games_kind_check;
ALTER TABLE games ADD CONSTRAINT games_kind_check CHECK (kind IN ('slots', 'crash', 'table', 'jackpot', 'live', 'virtual'));
