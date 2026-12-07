-- name: SportCounts :many
-- Every sport with its count of live and upcoming events.
SELECT s.key, count(e.id)::int AS events, (count(e.id) FILTER (WHERE e.status = 'live'))::int AS live
FROM sports s
LEFT JOIN competitions c ON c.sport = s.key
LEFT JOIN events e ON e.competition_id = c.id AND e.status <> 'finished'
GROUP BY s.key
ORDER BY s.key;

-- name: TopLeagues :many
SELECT id, sport, category, name FROM competitions WHERE featured_rank IS NOT NULL ORDER BY featured_rank, name;

-- name: ListEvents :many
-- A page of live and upcoming events by start time, then id; a filter left NULL (featured: false) doesn't filter.
SELECT e.id, c.sport, c.id AS competition_id, c.category, c.name AS competition, e.home, e.away, e.start_time,
    e.status, e.score_home, e.score_away,
    (SELECT count(*) FROM markets m WHERE m.event_id = e.id AND m.status = 'open')::int AS open_markets
FROM events e
JOIN competitions c ON c.id = e.competition_id
WHERE e.status <> 'finished'
  AND (sqlc.narg(sport)::text IS NULL OR c.sport = sqlc.narg(sport))
  AND (sqlc.narg(live)::boolean IS NULL OR (e.status = 'live') = sqlc.narg(live))
  AND (sqlc.narg(competition)::bigint IS NULL OR c.id = sqlc.narg(competition))
  AND (NOT @featured::boolean OR c.featured_rank IS NOT NULL)
  AND (sqlc.narg(after_start)::timestamptz IS NULL OR (e.start_time, e.id) > (sqlc.narg(after_start), sqlc.narg(after_id)::bigint))
ORDER BY e.start_time, e.id
LIMIT @lim;

-- name: GetEvent :one
SELECT e.id, c.sport, c.id AS competition_id, c.category, c.name AS competition, e.home, e.away, e.start_time,
    e.status, e.score_home, e.score_away,
    (SELECT count(*) FROM markets m WHERE m.event_id = e.id AND m.status = 'open')::int AS open_markets
FROM events e
JOIN competitions c ON c.id = e.competition_id
WHERE e.id = @id;

-- name: EventMarkets :many
-- The markets of events (of the types given, when types isn't NULL) with their outcomes, in the order they were
-- stored.
SELECT m.event_id, m.id, m.type, m.specifiers, m.status, o.id AS outcome_id, o.name, e.status AS event_status, e.start_time
FROM markets m
JOIN events e ON e.id = m.event_id
LEFT JOIN outcomes o ON o.market_id = m.id
WHERE m.event_id = ANY (@events::bigint[]) AND (sqlc.narg(types)::text[] IS NULL OR m.type = ANY (sqlc.narg(types)::text[]))
ORDER BY m.event_id, m.id, o.id;
