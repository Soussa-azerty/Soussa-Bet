-- Reverses 0015: play money goes, 0014's demo time comes back empty.
DROP TABLE demo_wallet_txns, demo_wallets;
ALTER TABLE game_launches DROP COLUMN demo;

CREATE TABLE demo_play_time (
    player_id bigint NOT NULL REFERENCES accounts (id),
    game_id   bigint NOT NULL REFERENCES games (id),
    day       date   NOT NULL,  -- Tunis day
    seconds   int    NOT NULL CHECK (seconds > 0),
    PRIMARY KEY (player_id, game_id, day)
);
GRANT SELECT, INSERT ON demo_play_time TO app;
GRANT UPDATE (seconds) ON demo_play_time TO app;
