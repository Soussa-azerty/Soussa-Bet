-- name: Sections :many
SELECT key, value FROM settings;

-- name: LockSections :many
-- Two owners saving at once queue up instead of losing a change.
SELECT key, value FROM settings FOR UPDATE;

-- name: Save :one
INSERT INTO settings (key, value, version, updated_by) VALUES ($1, $2, 1, $3)
ON CONFLICT (key) DO UPDATE
    SET value = excluded.value, version = settings.version + 1, updated_by = excluded.updated_by, updated_at = now()
RETURNING version;

-- name: AddHistory :exec
INSERT INTO settings_history (key, version, previous, value, changed_by) VALUES ($1, $2, $3, $4, $5);

-- name: History :many
-- A section's latest saves, newest first.
SELECT version, previous, value, changed_at FROM settings_history WHERE key = $1 ORDER BY version DESC LIMIT sqlc.arg(lim)::int;
