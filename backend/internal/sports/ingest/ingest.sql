-- name: AddSport :exec
INSERT INTO sports (key) VALUES (@key) ON CONFLICT DO NOTHING;

-- name: UpsertCompetition :one
INSERT INTO competitions (provider, provider_id, sport, category, name)
VALUES (@provider, @provider_id, @sport, @category, @name)
ON CONFLICT (provider, provider_id) DO UPDATE SET category = EXCLUDED.category, name = EXCLUDED.name
RETURNING id;

-- name: UpsertEvent :one
INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
VALUES (@provider, @provider_id, @competition_id, @home, @away, @start_time, @status, sqlc.narg(score_home), sqlc.narg(score_away))
ON CONFLICT (provider, provider_id) DO UPDATE SET competition_id = EXCLUDED.competition_id, home = EXCLUDED.home,
    away = EXCLUDED.away, start_time = EXCLUDED.start_time, status = EXCLUDED.status, score_home = EXCLUDED.score_home,
    score_away = EXCLUDED.score_away, updated_at = now()
RETURNING id;

-- name: EventByProviderID :one
SELECT id FROM events WHERE provider = @provider AND provider_id = @provider_id;

-- name: UpsertMarket :one
INSERT INTO markets (provider, provider_id, event_id, type, specifiers, status)
VALUES (@provider, @provider_id, @event_id, @type, @specifiers, @status)
ON CONFLICT (provider, provider_id) DO UPDATE SET type = EXCLUDED.type, specifiers = EXCLUDED.specifiers,
    status = EXCLUDED.status, updated_at = now()
RETURNING id, event_id;

-- name: UpsertOutcome :one
INSERT INTO outcomes (market_id, provider_id, name) VALUES (@market_id, @provider_id, @name)
ON CONFLICT (market_id, provider_id) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: Suspend :many
-- Suspends the provider's open markets that are in ids, or of event_id, or (live) of every live event: one of the
-- three is given, the others are NULL.
UPDATE markets m SET status = 'suspended', updated_at = now()
FROM events e
WHERE e.id = m.event_id AND m.provider = @provider AND m.status = 'open'
  AND (m.id = ANY (sqlc.narg(ids)::bigint[]) OR e.id = sqlc.narg(event_id) OR (sqlc.narg(live)::boolean AND e.status = 'live'))
RETURNING m.id, m.event_id;

-- name: SavePrices :exec
-- The price snapshot: a version never goes down, so an older write (a leader that lost its lock) changes nothing.
INSERT INTO current_prices (outcome_id, odds_centi, version)
SELECT unnest(@outcome_ids::bigint[]), unnest(@odds::int[]), unnest(@versions::bigint[])
ON CONFLICT (outcome_id) DO UPDATE SET odds_centi = EXCLUDED.odds_centi, version = EXCLUDED.version, updated_at = now()
WHERE current_prices.version < EXCLUDED.version;

-- name: LastVersion :one
SELECT coalesce(max(version), 0)::bigint FROM current_prices;

-- name: LoadBook :many
-- The provider's markets of events not finished, with their outcomes.
SELECT e.provider_id AS event, m.event_id, m.provider_id AS market, m.id AS market_id, m.type, m.specifiers, m.status,
    o.provider_id AS outcome, o.id AS outcome_id, o.name
FROM markets m
JOIN events e ON e.id = m.event_id
LEFT JOIN outcomes o ON o.market_id = m.id
WHERE m.provider = @provider AND e.status <> 'finished';
