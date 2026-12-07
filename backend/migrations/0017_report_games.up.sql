-- 0017 the reports' split by product and game (casino extras, piece 6; spec 2026-11-28 §6; approved by the user
-- 2026-11-29). Per player, Tunis business day, product and game: what report_daily keeps per player and day, filled by
-- the same hourly job (reports.AggregateHour) from ledger_txns.meta, idempotently. product is sports, casino,
-- liveCasino or jackpot (the weekly jackpot's prizes, kept apart so a game shows only its own play); game is the
-- game's slug, '' for sports and the jackpot. rounds: casino rounds or sports bets staked.
CREATE TABLE report_daily_games (
    account_id    bigint NOT NULL REFERENCES accounts (id),
    business_date date   NOT NULL,
    product       text   NOT NULL CHECK (product IN ('sports', 'casino', 'liveCasino', 'jackpot')),
    game          text   NOT NULL,
    stakes        bigint NOT NULL,  -- millimes
    wins          bigint NOT NULL,
    ggr           bigint NOT NULL,  -- stakes − wins
    rounds        int    NOT NULL,
    PRIMARY KEY (account_id, business_date, product, game)
);
CREATE INDEX report_daily_games_date ON report_daily_games (business_date);

GRANT SELECT, INSERT ON report_daily_games TO app;
GRANT UPDATE (stakes, wins, ggr, rounds) ON report_daily_games TO app;
