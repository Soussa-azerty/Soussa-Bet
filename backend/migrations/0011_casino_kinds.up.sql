-- 0011 virtuals dropped (Session 22, 2026-11-23; O14 closed): games.kind no longer takes 'virtual'.
-- A database from before keeps its old virtual games (the fake's 4) and their rounds: they're disabled here, so the
-- catalog sync, which only updates enabled games it no longer lists, never writes those rows again. NOT VALID keeps
-- them as they are; every new or changed row is checked. Production holds no casino rows yet, so there it's only the
-- new CHECK.
UPDATE games SET enabled = false WHERE kind = 'virtual';
ALTER TABLE games DROP CONSTRAINT games_kind_check;
ALTER TABLE games ADD CONSTRAINT games_kind_check CHECK (kind IN ('slots', 'crash', 'table', 'jackpot', 'live')) NOT VALID;
