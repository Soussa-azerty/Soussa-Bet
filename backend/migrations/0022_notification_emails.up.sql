-- The email copy of in-app notifications (Resend; user, 2026-12-07). The worker plans one row per new notification:
-- queued when the topic's email channel is on and the player has an email, skipped otherwise; then sends what's due
-- with retries, like sms_messages. No address or text is stored: both are read and rendered when sent.
CREATE TABLE notification_emails (
    notification_id bigint      PRIMARY KEY REFERENCES notifications (id),
    status          text        NOT NULL CHECK (status IN ('queued', 'sent', 'dead', 'skipped')),
    attempts        int         NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    provider_id     text,
    last_error      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);
CREATE INDEX notification_emails_due ON notification_emails (next_attempt_at, notification_id) WHERE status = 'queued';
-- Planning looks back a day for notifications without a row.
CREATE INDEX notifications_created ON notifications (created_at);

GRANT SELECT, INSERT, UPDATE ON notification_emails TO app;
