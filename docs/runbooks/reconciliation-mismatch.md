# Reconciliation mismatch (alert `LedgerReconcileMismatch`, M13 Task 13.5)

The worker reconciles yesterday's books (Tunis time) at 00:30: `ledger.Reconcile` reads one snapshot and stores its
report in `reconciliation_runs` (`clean`, `report` jsonb). Any mismatch pages. Severity S1 ([incident.md](incident.md)).

## What the report holds

| Key | Means |
| --- | --- |
| `walletMismatches` `{walletId, balanceMillimes, entriesMillimes}` | the wallet's stored balance isn't the sum of its entries |
| `txnImbalances` `{txnId, sumMillimes}` | a transaction's entries don't sum to zero |
| `dayBreaks` `{walletId, openingMillimes, movesMillimes, closingMillimes}` | that day's opening + moves isn't its closing balance |

## First three checks

1. The report: `SELECT business_date, report FROM reconciliation_runs WHERE NOT clean ORDER BY id DESC LIMIT 1;`
   Which wallets and transactions, and whose (wallets → accounts: a player, a counter, the house)?
2. The ledger rows behind them: the transactions' `kind`, `ref`, `meta` (product, bet, round, payment) and time. Is
   it one product, one counter or one release?
3. Anything outside the code: a manual SQL session that day, a restore, a migration. `app` can only insert into the
   ledger, so an UPDATE there came from an owner or migrator login.

## Stop the damage

- Pause the accounts involved (owner: `POST /api/office/accounts/{id}/pause`) so no more money moves through them.
- If one product's postings are wrong, take it offline (a rollback of the release that changed it:
  [deploy-rollback.md](deploy-rollback.md)).
- Don't fix balances in place. The correction is a new posting through the ledger code, by an engineer, with the
  owner's written decision. Keep the report row; the next run shows whether the correction holds.

## Afterwards

Check again without waiting for 00:30: `DATABASE_URL=… soussabet reconcile 2026-12-05` (a Tunis day). It prints the
report, stores it in `reconciliation_runs` like the nightly run, and exits 1 if the books don't add up; it pages nobody.
Write a test that reproduces the cause before the fix.

Call: on-call engineer and the owner, now.
