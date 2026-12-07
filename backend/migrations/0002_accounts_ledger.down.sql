-- Reverses 0002 (dropping ledger_entries drops its partitions).
DROP TABLE reconciliation_runs, idempotency_keys, ledger_txn_scopes, ledger_entries, ledger_txns, wallets,
    contacts, account_profiles, accounts;
DROP SEQUENCE public_id_super_admin, public_id_admin, public_id_player,
    ref_tx, ref_tp, ref_dp, ref_wd, ref_cc, ref_cb, ref_rq, ref_pw, ref_si, ref_bt;
