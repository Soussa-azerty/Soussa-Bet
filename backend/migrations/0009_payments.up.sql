-- 0009 payments (plan Task 9.2; spec §5.14, §9, §10.5). The plan names it 0008, which M8's cashback took. Grants name
-- each object (tables belong to the migrating login).

-- One row per online deposit (DP-) or withdrawal (WD-).
-- A deposit is credited only from a verified webhook; its credit (gateway → the player, debt first) posts under the
-- deposit's own reference: pending → succeeded, or failed (a later success still credits: the player paid).
-- A withdrawal's reference is its hold's (cash → hold), committed before the provider is asked:
--   unsent  held, the provider hasn't accepted it yet (an outage keeps it held, spec §11.6)
--   pending the provider has it        manual  the owner processes it (O15)
--   succeeded paid out (hold → gateway)  failed  the hold went back to cash
-- flag: a webhook the app won't act on by itself (an amount that differs, a provider reference that differs, an
-- outcome contradicting the one already applied); the owner looks at it.
CREATE TABLE payments (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ref           text        NOT NULL UNIQUE,
    player_id     bigint      NOT NULL REFERENCES accounts (id),
    direction     text        NOT NULL CHECK (direction IN ('deposit', 'withdrawal')),
    method        text        NOT NULL,
    provider      text        NOT NULL,
    provider_ref  text,                                  -- the provider's own reference, once it gave one
    amount        bigint      NOT NULL CHECK (amount > 0),  -- millimes
    status        text        NOT NULL,
    flag          text        CHECK (flag IN ('amount_mismatch', 'provider_ref_mismatch', 'conflicting_outcome')),
    redirect_url  text,                                  -- a deposit's hosted page
    hold_txn_id   bigint      UNIQUE REFERENCES ledger_txns (id),  -- a withdrawal's hold
    settle_txn_id bigint      UNIQUE REFERENCES ledger_txns (id),  -- the deposit's credit, or the payout or the release
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref),
    CONSTRAINT payments_ref CHECK (ref ~ CASE direction WHEN 'deposit' THEN '^DP-[0-9]+$' ELSE '^WD-[0-9]+$' END),
    CONSTRAINT payments_method CHECK (method IN ('card', 'mobile', 'bank')
                                      OR (direction = 'deposit' AND method IN ('eWallet', 'voucher'))),
    CONSTRAINT payments_status CHECK (CASE direction
        WHEN 'deposit' THEN status IN ('pending', 'succeeded', 'failed')
        ELSE status IN ('unsent', 'pending', 'manual', 'succeeded', 'failed') END),
    CONSTRAINT payments_hold CHECK ((direction = 'withdrawal') = (hold_txn_id IS NOT NULL)),
    -- Money moved exactly when it closed with money: a credited deposit, a withdrawal paid out or given back.
    CONSTRAINT payments_settled CHECK ((settle_txn_id IS NOT NULL)
        = (status = 'succeeded' OR (direction = 'withdrawal' AND status = 'failed')))
);
-- The owner's queue: withdrawals waiting for them or never sent, and flagged payments.
CREATE INDEX payments_owner_queue ON payments (created_at) WHERE status IN ('unsent', 'manual') OR flag IS NOT NULL;

-- Every webhook delivery, inserted once when it's handled. A verified event keeps its provider event ID, which a
-- retry repeats; an unverified delivery keeps none (a forged ID can't take a real event's place) and at most 4 KiB.
-- A verified event for a payment not found yet (it beat the deposit's commit) isn't stored: the provider retries.
CREATE TABLE payment_events (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider    text        NOT NULL,
    event_id    text,
    verified    boolean     NOT NULL,
    payload     bytea       NOT NULL,                    -- the raw body
    payment_id  bigint      REFERENCES payments (id),
    outcome     text        NOT NULL CHECK (outcome IN ('applied', 'ignored', 'flagged', 'rejected')),
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, event_id),
    CONSTRAINT payment_events_verified CHECK (verified = (event_id IS NOT NULL)),
    CONSTRAINT payment_events_rejected CHECK ((outcome = 'rejected') = NOT verified),
    CONSTRAINT payment_events_unverified_size CHECK (verified OR octet_length(payload) <= 4096)
);

GRANT SELECT, INSERT ON payments TO app;
GRANT UPDATE (provider_ref, status, flag, redirect_url, settle_txn_id, updated_at) ON payments TO app;
GRANT SELECT, INSERT ON payment_events TO app;
