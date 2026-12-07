-- name: Insert :exec
INSERT INTO audit_log (actor_id, action, target_id, before, after, ip) VALUES ($1, $2, $3, $4, $5, $6);

-- name: List :many
-- Newest first; the cursor is the last id of the previous page.
SELECT l.id, l.at, l.action, l.before, l.after, host(l.ip)::text AS ip,
       a.public_id AS actor_public_id, a.display_name AS actor_name,
       t.public_id AS target_public_id, t.display_name AS target_name
FROM audit_log l
LEFT JOIN accounts a ON a.id = l.actor_id
LEFT JOIN accounts t ON t.id = l.target_id
WHERE sqlc.narg(before)::bigint IS NULL OR l.id < sqlc.narg(before)::bigint
ORDER BY l.id DESC
LIMIT sqlc.arg(page_size)::int;
