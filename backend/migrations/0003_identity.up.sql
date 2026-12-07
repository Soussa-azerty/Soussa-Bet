-- 0003 identity (plan Task 4.1; spec §5.4–§5.5, §5.15–§5.17, §9, §10.3–§10.4).
-- Secrets are never stored in clear: passwords as Argon2id hashes, session/device tokens and codes as hashes or
-- HMACs, TOTP secrets and SMS text sealed with the app keyring (key_id names the key). The app can't change or
-- remove sign-in events or audit rows. Grants name each object (tables belong to the migrating login).

CREATE TABLE credentials (
    account_id    bigint PRIMARY KEY REFERENCES accounts (id),
    password_hash text        NOT NULL,                -- Argon2id PHC string, pepper from the keyring
    must_change   boolean     NOT NULL DEFAULT false,  -- a staff reset asked for a new password at next sign-in
    changed_at    timestamptz NOT NULL DEFAULT now()
);

-- Staff second factor (RFC 6238). last_step blocks reusing a code inside its window.
CREATE TABLE totp (
    account_id   bigint PRIMARY KEY REFERENCES accounts (id),
    secret_enc   bytea       NOT NULL,
    key_id       text        NOT NULL,
    confirmed_at timestamptz,          -- NULL until the first code confirms the enrolment
    last_step    bigint
);

-- A device is a browser, known by the random token in its __Host-sb_dev cookie (only the SHA-256 is kept). One
-- browser can carry several accounts' devices (a shared family PC).
CREATE TABLE devices (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint      NOT NULL REFERENCES accounts (id),
    token_hash bytea       NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('phone', 'desktop')),
    label      text        NOT NULL,  -- from the user agent: "iPhone · Safari"
    first_seen timestamptz NOT NULL DEFAULT now(),
    last_seen  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT devices_one_per_browser UNIQUE (account_id, token_hash)
);

-- stage: staff sign in in steps — 'totp' until the code is checked, 'password' while a forced change is due.
CREATE TABLE sessions (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id    bigint      NOT NULL REFERENCES accounts (id),
    device_id     bigint      NOT NULL REFERENCES devices (id),
    token_hash    bytea       NOT NULL UNIQUE,  -- SHA-256 of the __Host-sb_sess token; looked up on every request
    ip            inet        NOT NULL,         -- one IP per session: a change ends it
    remember      boolean     NOT NULL,
    stage         text        NOT NULL DEFAULT 'active' CHECK (stage IN ('totp', 'password', 'active')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    revoke_reason text                          -- IP_CHANGED, DEVICE_CHANGED, SIGNED_OUT_ELSEWHERE, LOGOUT, …
);
CREATE INDEX sessions_live ON sessions (account_id) WHERE revoked_at IS NULL;

-- SI- rows: every sign-in outcome. account_id is NULL when the mobile matched no account.
CREATE TABLE sign_in_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref        text        NOT NULL UNIQUE,
    account_id bigint      REFERENCES accounts (id),
    device_id  bigint      REFERENCES devices (id),
    ip         inet        NOT NULL,
    result     text        NOT NULL,  -- ok, invalid_credentials, refused_status, device_in_use, totp_failed, …
    at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sign_in_events_account ON sign_in_events (account_id, at);

-- One-time SMS codes, kept only as an HMAC bound to what they confirm (an amount, a device).
CREATE TABLE otp_challenges (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    purpose    text        NOT NULL CHECK (purpose IN ('signup_mobile', 'device_takeover', 'counter_cashout')),
    subject_id bigint      REFERENCES accounts (id),  -- NULL for a sign-up, which has no account yet
    code_hmac  bytea       NOT NULL,
    attempts   int         NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX otp_challenges_subject ON otp_challenges (purpose, subject_id, created_at);

-- Fixed-window counters for the app's rate limits (login, OTP, reset, code checks); a job deletes old windows.
CREATE TABLE rate_limit_buckets (
    key          text        NOT NULL,  -- login:m:<blind index>, login:ip:<ip>, …
    window_start timestamptz NOT NULL,
    count        int         NOT NULL,
    PRIMARY KEY (key, window_start)
);

-- PW- rows: a player's reset request (by mobile) or a staff reset of an account.
CREATE TABLE password_reset_requests (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref         text        NOT NULL UNIQUE,
    kind        text        NOT NULL CHECK (kind IN ('request', 'staff')),
    mobile_bidx bytea,                              -- requests: what was typed, as a blind index
    account_id  bigint      REFERENCES accounts (id),  -- NULL when the mobile matched no account
    status      text        NOT NULL CHECK (status IN ('queued', 'done', 'no_account', 'limited')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    handled_by  bigint      REFERENCES accounts (id),
    handled_at  timestamptz
);
CREATE INDEX password_reset_requests_queue ON password_reset_requests (created_at) WHERE status = 'queued';

-- Owner settings: one row per section (signIn, counters, …) holding only what the owner changed; the code holds
-- the defaults. Every change keeps the previous value in settings_history.
CREATE TABLE settings (
    key        text        PRIMARY KEY,
    value      jsonb       NOT NULL,
    version    int         NOT NULL,
    updated_by bigint      NOT NULL REFERENCES accounts (id),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE settings_history (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key        text        NOT NULL,
    version    int         NOT NULL,
    previous   jsonb,
    value      jsonb       NOT NULL,
    changed_by bigint      NOT NULL REFERENCES accounts (id),
    changed_at timestamptz NOT NULL DEFAULT now()
);

-- Every staff action: who, what, on whom, before/after (secrets removed by the code), from which IP.
CREATE TABLE audit_log (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id  bigint      REFERENCES accounts (id),  -- NULL for the system
    action    text        NOT NULL,                  -- settings.update, password.reset, account.pause, …
    target_id bigint      REFERENCES accounts (id),
    before    jsonb,
    after     jsonb,
    ip        inet,
    at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_at ON audit_log (at);

-- The SMS outbox: written in the same transaction as the business change, sent by the worker with retries. The
-- number and the text are sealed (the text carries codes and passwords) and the text is wiped once sent; the
-- blind index counts each mobile's messages for the daily cap.
CREATE TABLE sms_messages (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    mobile_enc      bytea       NOT NULL,
    mobile_bidx     bytea       NOT NULL,
    body_enc        bytea,                 -- NULL once sent or given up
    key_id          text        NOT NULL,
    template        text        NOT NULL,  -- otp, cashout_code, counter_cashout_code, new_password, device_takeover
    lang            text        NOT NULL CHECK (lang IN ('en', 'fr', 'ar')),
    status          text        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sent', 'dead')),
    attempts        int         NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    provider_id     text,
    last_error      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);
CREATE INDEX sms_messages_due ON sms_messages (next_attempt_at) WHERE status = 'queued';
CREATE INDEX sms_messages_mobile ON sms_messages (mobile_bidx, created_at);

GRANT SELECT, INSERT, UPDATE ON credentials, totp, devices, sessions, otp_challenges, password_reset_requests,
    settings, sms_messages TO app;
GRANT SELECT, INSERT ON sign_in_events, settings_history, audit_log TO app;
GRANT SELECT, INSERT, UPDATE, DELETE ON rate_limit_buckets TO app;
