-- The owner's per-player RTP report (casino extras, piece 4; spec 2026-11-28 §4): settled real-money rounds since
-- @since (demo play has no rounds; jackpot prizes aren't rounds).

-- name: PlayerReturns :many
SELECT p.public_id, p.display_name, c.public_id AS counter, count(*)::bigint AS rounds,
       sum(r.stake)::bigint AS staked, sum(r.win)::bigint AS won
FROM game_rounds r JOIN accounts p ON p.id = r.player_id JOIN accounts c ON c.id = p.parent_id
WHERE r.status = 'settled' AND r.created_at >= @since::timestamptz
GROUP BY p.id, p.public_id, p.display_name, c.public_id
ORDER BY sum(r.stake) DESC, p.id;

-- name: PlayerGameReturns :many
SELECT g.slug, g.title, count(*)::bigint AS rounds, sum(r.stake)::bigint AS staked, sum(r.win)::bigint AS won
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.player_id = @player_id AND r.status = 'settled' AND r.created_at >= @since::timestamptz
GROUP BY g.id, g.slug, g.title
ORDER BY sum(r.stake) DESC, g.id;

-- name: PlayerByPublicID :one
SELECT id FROM accounts WHERE public_id = @public_id AND role = 'player';
