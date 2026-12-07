# Restore (M13 Task 13.4)

Targets: RPO ≤ 5 minutes, RTO ≤ 2 hours (spec §11.4). Two copies exist, or will:

- **Point-in-time recovery (PITR)** by OVH, 14 days on the *Production* plan (spec §11.2; staging's *Discovery*:
  2 days). The plan's Task 13.1 says 30 days, which is OVH's *Advanced* plan: the user decided on *Production*.
- **A daily logical dump**, encrypted with `age` to the R2 `backups-<env>` bucket, kept 90 days (the bucket's
  lifecycle rule). The dump job is part of Task 13.1 and doesn't exist yet.

PII in the database is encrypted with the keyring (key IDs, rotation): a restore is only readable with the keyring
from `deploy/secrets/<env>.enc.yaml` that still holds every key ID the data uses. Never drop an old key at rotation
until no row uses it (Task 13.1's key-rotation runbook).

## When

Data was destroyed or corrupted (a bad migration, a mistaken manual change, an attack) and can't be fixed forward,
or both database nodes are lost. The owner decides: a restore to a past point loses everything after it (bets,
deposits, counter cash), and those must be rebuilt from the providers' and counters' records.

## How

1. Freeze: a Cloudflare custom rule blocking `/api/*` and the hooks host (the dashboard is fastest), then stop the
   api and worker containers. Nothing must write to the old database from here.
2. Pick the time: just before the damage (the audit log, the ledger's last good ref, the migration's start).
3. OVH: restore the cluster to that time into a **new** service (never over the old one; keep it for evidence).
   The exact steps are in OVH's docs for Public Cloud Databases (not yet checked against a live account).
4. A PITR copy holds the whole cluster, roles included. From the logical dump instead: a new service,
   `deploy/db/bootstrap.sql` first (the roles), then the dump. Either way, `soussabet migrate` after (a no-op when the
   schema matches the image).
5. Check before opening: the ledger reconciles (`soussabet reconcile <day>`, see
   [reconciliation-mismatch.md](reconciliation-mismatch.md)), row counts and the last refs match the chosen time, a
   test sign-in works (the keyring reads PII).
6. Point the app at it: the database URL in the sops file, then `deploy.sh` (or edit `.env` on the VMs and restart).
7. Rebuild what happened after the restore point from the payment provider's reports, the aggregator's round
   history, the feed's results and the counters' drawers, as new postings with the owner.

## Drill (13.4 Step 2, blocked)

Restore production-size data (generated, never real players' data on a scratch box) into a scratch instance; check
reconciliation; record each step's time in `docs/drills/<date>.md` against the 2-hour RTO. Waits for the OVH account
and Task 13.1's dump job.

Call: the owner (decides the point), on-call engineer, OVH support [OVH SUPPORT CONTRACT].
