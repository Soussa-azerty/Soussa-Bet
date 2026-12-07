-- The lobby's most-played row (casino extras, piece 4; spec 2026-11-28 §4): enabled games other than live tables,
-- by their settled real-money rounds since @since (demo play has no rounds; jackpot prizes aren't rounds), with each
-- game's biggest single win.
-- name: TopGames :many
SELECT sqlc.embed(g), count(*)::bigint AS rounds, max(r.win)::bigint AS biggest_win
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.status = 'settled' AND r.created_at >= @since::timestamptz AND g.enabled AND g.kind <> 'live'
GROUP BY g.id
ORDER BY count(*) DESC, g.id
LIMIT 10;
