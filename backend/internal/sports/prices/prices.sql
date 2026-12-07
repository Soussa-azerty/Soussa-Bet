-- name: Notify :exec
SELECT pg_notify('prices', @payload::text);

-- name: Listen :exec
LISTEN prices;

-- name: Snapshot :many
-- The price book of the events not finished, for an API instance's cache (a market without prices still has its
-- status).
SELECT m.event_id, m.id AS market_id, m.status, o.id AS outcome_id, cp.odds_centi, cp.version
FROM markets m
JOIN events e ON e.id = m.event_id
LEFT JOIN outcomes o ON o.market_id = m.id
LEFT JOIN current_prices cp ON cp.outcome_id = o.id
WHERE e.status <> 'finished';
