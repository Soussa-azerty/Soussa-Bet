-- Indexes for queries that could only scan the whole table (found 2026-12-06 by EXPLAIN (GENERIC_PLAN) of every
-- sqlc query with enable_seqscan off). Plain CREATE INDEX: the tables are empty at launch. On a live database with
-- data, run each as CREATE INDEX CONCURRENTLY by hand first (IF NOT EXISTS makes this file a no-op then).

-- A row per sign-in: the counter's player list, the staff account list and the Security page read by account.
CREATE INDEX IF NOT EXISTS sessions_account_created ON sessions (account_id, created_at DESC);
-- The player's Movements join each ledger row to its cash-out code.
CREATE INDEX IF NOT EXISTS cashout_codes_hold_txn ON cashout_codes (hold_txn_id);
-- The welcome offer's first-deposit check.
CREATE INDEX IF NOT EXISTS payments_player ON payments (player_id);
