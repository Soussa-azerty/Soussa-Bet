# Incident (M13 Task 13.5)

For anything that pages or that a player, counter or provider reports and that hurts more than one person. Alerts and
their first checks: [alerts.md](alerts.md). People and channels: [oncall.md](../oncall.md).

## Start

1. Say it in [INCIDENT CHANNEL]: what's broken, since when, who leads. The first on-call engineer leads until they
   hand over. One person speaks for the incident to the owner and to providers.
2. Severity:
   - **S1:** money wrong or at risk (reconciliation mismatch, double credits, a guessed code paid), players can't
     sign in or withdraw, or data exposed. Call the owner now, any hour.
   - **S2:** one product down (sports, casino, payments, counter cash-outs), the others fine. Owner within 1 hour.
   - **S3:** degraded (slow, one VM down, alerts with a working fallback). Next working day.
3. Freeze deploys (nobody merges to `main`) until the incident ends, except the fix or a rollback.

## Money rules (every severity)

- The ledger is append-only: never `UPDATE` or `DELETE` ledger rows or balances. A correction is a new posting through
  the ledger code, made by an engineer, with the owner's written decision in the incident notes.
- Stop the movement before fixing the books: pause the account (owner: `POST /api/office/accounts/{id}/pause`, every
  session ends), pause the counter (its admin account), or take the product offline (a rollback, or the provider's
  kill switch). Stop the worker only if it's the cause: its jobs (code expiry, cashback, settlement) are safe to
  repeat and catch up when it starts again, but nothing expires or settles while it's stopped.
- Keep evidence: export the rows involved (CSV) into the incident notes before anything changes them.

## Talking to people

- Players: there's no status page yet ([STATUS PAGE]); counters hear it from their super admin, by phone.
- Personal data exposed: the owner decides on notification under Tunisian data-protection rules (O1, O2): log what,
  whose and since when.

## End

- The fix is deployed, the alert has stayed quiet for an hour, and for S1 the next reconciliation is clean.
- Within 5 working days: a written review in `docs/incidents/<date>-<name>.md` — timeline, cause, what stopped the
  damage, what changes (a test, an alert, a runbook line). No blame.
