-- 0005 read path for the office (plan Task 5.5; schema reviewed 2026-11-05). Index only. (A transaction's entries
-- are already indexed: ledger_entries_txn, migration 0002.)

-- Subtree reads (accounts list, network): accounts whose ancestors contain the actor (`ancestors @> ARRAY[actor]`).
CREATE INDEX accounts_ancestors ON accounts USING gin (ancestors);
