-- Catalog sync (Task 10.3): a game the aggregator lists is added or brought up to date (and enabled again); the slug
-- never changes once given.
-- name: UpsertGame :exec
INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, category, badge, featured, rtp_variants, rtp_bp,
                   min_millimes, max_millimes, synced_at)
VALUES (@provider, @provider_game_id, @slug, @title, @studio, @kind, sqlc.narg(category), sqlc.narg(badge), @featured,
        @rtp_variants::int[], @rtp_bp, sqlc.narg(min_millimes), sqlc.narg(max_millimes), @synced_at)
ON CONFLICT (provider, provider_game_id) DO UPDATE SET
    title = excluded.title, studio = excluded.studio, kind = excluded.kind, category = excluded.category,
    badge = excluded.badge, featured = excluded.featured, rtp_variants = excluded.rtp_variants, rtp_bp = excluded.rtp_bp,
    min_millimes = excluded.min_millimes, max_millimes = excluded.max_millimes, enabled = true,
    synced_at = excluded.synced_at;

-- name: DisableMissing :exec
UPDATE games SET enabled = false, synced_at = @synced_at
WHERE provider = @provider AND enabled AND NOT (provider_game_id = ANY (@listed::text[]));

-- The lobby (Task 10.3): enabled games, in catalog order, after the cursor's game.
-- name: Lobby :many
SELECT * FROM games
WHERE enabled
  AND (sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind))
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category))
  AND (sqlc.narg(studio)::text IS NULL OR studio = sqlc.narg(studio))
  AND (sqlc.narg(q)::text IS NULL OR strpos(lower(title), lower(sqlc.narg(q))) > 0)
  AND (NOT @featured_only::boolean OR featured)
  AND id > @after
ORDER BY id
LIMIT @page_size;

-- name: GameBySlug :one
SELECT * FROM games WHERE slug = @slug AND enabled;

-- A launch (Task 10.4; 0015): only the token's hash is kept; demo marks a launch on play money.
-- name: InsertLaunch :exec
INSERT INTO game_launches (token_hash, player_id, game_id, created_at, expires_at, demo)
VALUES (@token_hash, @player_id, @game_id, @created_at, @expires_at, @demo);

-- A player's play money on a Tunis day (0015): the full day's amount until the day's first demo stake makes the row.
-- name: DemoBalance :one
SELECT coalesce((SELECT balance FROM demo_wallets WHERE player_id = @player_id AND day = @day), @daily::bigint)::bigint AS balance;

-- The RTP page (Task 10.6): a game this aggregator serves, locked while its choice is pushed.
-- name: GameForRTP :one
SELECT * FROM games WHERE slug = @slug AND provider = @provider AND enabled FOR UPDATE;

-- name: SetRTPInForce :exec
UPDATE games SET rtp_bp = @rtp_bp WHERE id = @id;

-- name: SetRTPReadOnly :exec
UPDATE games SET rtp_editable = false WHERE id = @id;

-- name: RTPGames :many
SELECT * FROM games WHERE enabled ORDER BY id;

-- Game history (Task 10.7): the player's rounds in [start_at, end_at), newest first, of the kinds asked for (all when
-- none), after the cursor's round.
-- name: Rounds :many
SELECT r.id, r.round_id, r.stake, r.win, r.unpaid, r.status, r.cashed_out_centi, r.crashed_centi, r.created_at, g.slug, g.title, g.kind
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.player_id = @player_id AND r.created_at >= @start_at::timestamptz AND r.created_at < @end_at::timestamptz
  AND (cardinality(@kinds::text[]) = 0 OR g.kind = ANY (@kinds::text[]))
  AND (r.created_at, r.id) < (@before_at::timestamptz, @before_id::bigint)
ORDER BY r.created_at DESC, r.id DESC
LIMIT @page_size;

-- name: RoundTotals :one
SELECT coalesce(sum(r.stake), 0)::bigint AS stake, coalesce(sum(r.win), 0)::bigint AS win, count(*)::bigint AS rounds
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.player_id = @player_id AND r.created_at >= @start_at::timestamptz AND r.created_at < @end_at::timestamptz
  AND (cardinality(@kinds::text[]) = 0 OR g.kind = ANY (@kinds::text[]));

-- name: RoundCounts :many
SELECT g.kind, count(*)::bigint AS rounds
FROM game_rounds r JOIN games g ON g.id = r.game_id
WHERE r.player_id = @player_id AND r.created_at >= @start_at::timestamptz AND r.created_at < @end_at::timestamptz
GROUP BY g.kind;
