-- 0014 demo play time: a signed-in player gets 3 minutes of demo per game and Tunis day, counted while the game
-- page is on screen. The page pays for each chunk before playing it (internal/casino/launch.go); seconds never pass
-- the limit, which lives in the code.
CREATE TABLE demo_play_time (
    player_id bigint NOT NULL REFERENCES accounts (id),
    game_id   bigint NOT NULL REFERENCES games (id),
    day       date   NOT NULL,  -- Tunis day
    seconds   int    NOT NULL CHECK (seconds > 0),
    PRIMARY KEY (player_id, game_id, day)
);

GRANT SELECT, INSERT ON demo_play_time TO app;
GRANT UPDATE (seconds) ON demo_play_time TO app;
