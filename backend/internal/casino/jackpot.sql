-- The weekly jackpot's screens (casino extras, piece 3; spec 2026-11-28 §3). No query here reads drop_at, the
-- secret drop moment: only the stake path (casino/wallet) compares it.

-- The lobby banner: the unwon tiers of weeks that have started (the running one and any left over); each grows with
-- its share of its week's stakes (piece B).
-- name: JackpotPool :many
SELECT tier, amount, stake_share_ppm, starts_at, ends_at
FROM jackpot_drops WHERE won_at IS NULL AND starts_at <= @now::timestamptz;

-- The banner's winners: the latest win per tier since the running week started, with the winner's display name
-- (masked before it leaves the server) and what they were paid (the starting amount for a win before 0018).
-- name: JackpotWins :many
SELECT DISTINCT ON (d.tier) d.tier, coalesce(d.paid, d.amount)::bigint AS paid, d.won_at::timestamptz AS won_at, a.display_name
FROM jackpot_drops d JOIN accounts a ON a.id = d.won_by
WHERE d.won_at >= (SELECT max(starts_at) FROM jackpot_drops WHERE starts_at <= @now::timestamptz)
ORDER BY d.tier, d.won_at DESC;

-- Saves one at a time, so two can't both start now or both be the next week.
-- name: LockJackpot :exec
SELECT pg_advisory_xact_lock(hashtext('jackpot_drops'));

-- name: LastJackpotWeek :one
SELECT starts_at, ends_at FROM jackpot_drops ORDER BY starts_at DESC LIMIT 1;

-- name: InsertJackpotDrop :exec
INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by, stake_share_ppm)
VALUES (@tier, @amount, @starts_at, @ends_at, @drop_at, @set_by, @stake_share_ppm);

-- The owner's page: the latest 22 weeks (the next, the running one and 20 past), minor before major.
-- name: JackpotWeeks :many
SELECT d.tier, d.amount, d.starts_at, d.ends_at, d.won_at, d.stake_share_ppm, d.paid, w.public_id AS winner, g.title AS game
FROM jackpot_drops d LEFT JOIN accounts w ON w.id = d.won_by LEFT JOIN games g ON g.id = d.game_id
ORDER BY d.starts_at DESC, d.tier = 'major'
LIMIT 44;

-- A tier's growth: the real-money stakes of rounds started in [from, to] (demo play has no rounds; a cancelled round
-- gave its stake back). Read by the stake path's claim and by the banner.
-- name: JackpotStakes :one
SELECT coalesce(sum(stake), 0)::bigint FROM game_rounds
WHERE status <> 'cancelled' AND created_at >= @from_at::timestamptz AND created_at <= @to_at::timestamptz;
