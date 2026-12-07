-- name: PlanEmails :execrows
-- One row per notification of the last day that has none: queued when the player has an email and wants this
-- topic by email (security always; a missing preference is the default, sqlc.arg(default_topics)), skipped otherwise.
INSERT INTO notification_emails (notification_id, status)
SELECT n.id,
       CASE WHEN c.email_enc IS NOT NULL
                 AND (n.topic = 'security' OR coalesce(p.enabled, n.topic = ANY (sqlc.arg(default_topics)::text[])))
            THEN 'queued' ELSE 'skipped' END
FROM notifications n
LEFT JOIN contacts c ON c.account_id = n.player_id
LEFT JOIN notification_prefs p ON p.player_id = n.player_id AND p.topic = n.topic AND p.channel = 'email'
WHERE n.created_at > sqlc.arg(since)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM notification_emails e WHERE e.notification_id = n.id)
ON CONFLICT (notification_id) DO NOTHING;

-- name: NextEmail :one
-- SKIP LOCKED: several senders never pick the same email. Due by the caller's clock or the database's.
SELECT e.notification_id, e.attempts, n.player_id, n.template, n.data, c.email_enc, c.key_id,
       coalesce(pl.language, 'fr')::text AS lang
FROM notification_emails e
JOIN notifications n ON n.id = e.notification_id
JOIN contacts c ON c.account_id = n.player_id
LEFT JOIN players pl ON pl.account_id = n.player_id
WHERE e.status = 'queued' AND e.next_attempt_at <= greatest(sqlc.arg(now)::timestamptz, now())
ORDER BY e.next_attempt_at, e.notification_id
LIMIT 1 FOR UPDATE OF e SKIP LOCKED;

-- name: MarkEmailSent :exec
UPDATE notification_emails SET status = 'sent', provider_id = $2, sent_at = $3, attempts = attempts + 1
WHERE notification_id = $1;

-- name: RetryEmail :exec
UPDATE notification_emails SET attempts = $2, next_attempt_at = $3, last_error = $4 WHERE notification_id = $1;

-- name: MarkEmailDead :exec
UPDATE notification_emails SET status = 'dead', attempts = $2, last_error = $3 WHERE notification_id = $1;
