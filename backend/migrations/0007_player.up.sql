-- 0007 player (plan Task 7.1; spec §5.8, §5.10, §5.15, §9). No column for an ID document anywhere (the user's
-- decision: no CIN, no ID checks). Grants name each object (tables belong to the migrating login).

-- What a player chose, beside the account. Their counter is accounts.parent_id; name, mobile, date of birth,
-- governorate and address already live in accounts, contacts and account_profiles.
CREATE TABLE players (
    account_id        bigint      PRIMARY KEY REFERENCES accounts (id),
    language          text        NOT NULL DEFAULT 'fr' CHECK (language IN ('en', 'fr', 'ar')),  -- SMS and emails
    odds_format       text        NOT NULL DEFAULT 'decimal' CHECK (odds_format IN ('decimal', 'fractional')),
    marketing         boolean     NOT NULL DEFAULT false,
    welcome_offer     text        NOT NULL DEFAULT 'none' CHECK (welcome_offer IN ('sports', 'casino', 'none')),
    terms_accepted_at timestamptz,  -- online sign-up; NULL for a player opened at a counter
    details_locked_at timestamptz,  -- name and date of birth checked: corrections only at the counter (§5.8)
    verified_at       timestamptz   -- all three verification steps done
);
-- Players opened at a counter before this migration (M5) get their row; new ones get it when they're created.
INSERT INTO players (account_id) SELECT id FROM accounts WHERE role = 'player';

-- Proof of address (verification step 3): a file in R2 under verif/<player public ID>/, checked by the worker
-- (its first bytes match content_type) before a person reviews it. One open document per player at a time.
CREATE TABLE verification_documents (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id    bigint      NOT NULL REFERENCES accounts (id),
    object_key   text        NOT NULL UNIQUE,
    content_type text        NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png', 'application/pdf')),
    status       text        NOT NULL DEFAULT 'checking' CHECK (status IN ('checking', 'in_review', 'approved', 'rejected')),
    submitted_at timestamptz NOT NULL DEFAULT now(),
    reviewed_by  bigint      REFERENCES accounts (id),  -- NULL when the worker rejected the file
    reviewed_at  timestamptz,
    reason       text,                                  -- why it was rejected, shown to the player
    CONSTRAINT verification_documents_reviewed CHECK ((status IN ('approved', 'rejected')) = (reviewed_at IS NOT NULL)),
    CONSTRAINT verification_documents_reason CHECK ((status = 'rejected') = (reason IS NOT NULL))
);
CREATE UNIQUE INDEX verification_documents_one_open ON verification_documents (player_id) WHERE status IN ('checking', 'in_review');
CREATE INDEX verification_documents_queue ON verification_documents (submitted_at) WHERE status IN ('checking', 'in_review');

-- Safer gambling (§5.10): one loss limit over a period; lowering it applies now, raising or removing it waits 24 h
-- (pending_*). A break and a self-exclusion are the times they end. No deposit limit and no session timer, on purpose.
CREATE TABLE safer_settings (
    player_id             bigint      PRIMARY KEY REFERENCES accounts (id),
    loss_limit_period     text        CHECK (loss_limit_period IN ('day', 'week', 'month')),
    loss_limit            bigint      CHECK (loss_limit > 0),  -- millimes; NULL = no limit
    pending_period        text        CHECK (pending_period IN ('day', 'week', 'month')),
    pending_limit         bigint      CHECK (pending_limit > 0),  -- NULL with pending_from set = removing the limit
    pending_from          timestamptz,
    reality_check_minutes int         CHECK (reality_check_minutes > 0),
    break_until           timestamptz,
    excluded_until        timestamptz,
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT safer_settings_limit CHECK ((loss_limit IS NULL) = (loss_limit_period IS NULL)),
    CONSTRAINT safer_settings_pending CHECK ((pending_limit IS NULL) = (pending_period IS NULL)
        AND (pending_limit IS NULL OR pending_from IS NOT NULL))
);

-- The account's in-app notifications (Notifications page, "Recent"); text is made from template + data in the
-- reader's language.
CREATE TABLE notifications (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id  bigint      NOT NULL REFERENCES accounts (id),
    topic      text        NOT NULL CHECK (topic IN ('security', 'cashback', 'money', 'bets', 'live', 'offers')),
    template   text        NOT NULL,
    data       jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz
);
CREATE INDEX notifications_player ON notifications (player_id, created_at DESC, id DESC);

-- Which topics reach the player by which channel. A missing row is the default; security always goes by SMS.
CREATE TABLE notification_prefs (
    player_id bigint  NOT NULL REFERENCES accounts (id),
    topic     text    NOT NULL CHECK (topic IN ('cashback', 'money', 'bets', 'live', 'offers')),
    channel   text    NOT NULL CHECK (channel IN ('sms', 'email', 'push')),
    enabled   boolean NOT NULL,
    PRIMARY KEY (player_id, topic, channel)
);

-- Games the player starred (casino game slugs; the games table arrives with M11).
CREATE TABLE favourites (
    player_id  bigint      NOT NULL REFERENCES accounts (id),
    slug       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, slug)
);

GRANT SELECT, INSERT, UPDATE ON players, verification_documents, safer_settings, notifications, notification_prefs TO app;
GRANT SELECT, INSERT, DELETE ON favourites TO app;
