# Database failover (M13 Task 13.4)

Production runs OVHcloud managed PostgreSQL on the *Production* plan: a primary and a standby, private network only,
TLS (spec §11.2, backend/TOOLS.md Task 2.4). OVH promotes the standby when the primary fails; the service keeps its
address. Staging is on *Discovery* (one node): it has no standby to fail over to.

## What the app does

- Connections to the old primary break. Requests in flight fail (5xx); the pool (pgx) opens new connections on the
  next request. Statements time out after 5 s, idle transactions after 10 s (`internal/db/pool.go`), so nothing
  hangs on a dead connection for long.
- Money requests carry an `Idempotency-Key`: a player's retry after the failover is answered once. Aggregator and
  payment callbacks are idempotent on the provider's transaction or event ID, and providers retry them.
- The worker's leader locks (jobs, sports ingestion) live in database sessions: they end with the old primary, each
  instance waits 5 s and takes them again ([worker-failover.md](worker-failover.md)). Jobs and settlement are safe
  to repeat.
- Committed transactions survive only as far as replication had sent them: the standby's lag at the moment of the
  failover is what's lost (RPO target 5 minutes; `DatabaseReplicationLag` pages above 30 s once its rule exists).

## During

1. OVH control panel: the cluster's state (failing over, which node is primary). Alerts: `ApiNotReady`,
   `Api5xxRate`.
2. Both api instances ready again within 2 minutes (the target)? If not, restart the api containers: a pool stuck on
   the old address is the likely cause.
3. The worker: "worker leading" and "sports ingestion leading" in its logs after the failover.

## After

- Reconciliation: `soussabet reconcile <day>` now ([reconciliation-mismatch.md](reconciliation-mismatch.md)); the next 00:30 run covers the day too.
- Payments stuck pending since the failover: the provider's webhooks retry; check none waits past the provider's
  retry window.
- OVH rebuilds a standby on its own; until it's back, a second failure means a restore ([restore.md](restore.md)).

## Drill (13.4 Step 1, blocked)

On staging during the mixed load test (`deploy/load/mixed.js`): trigger a failover from OVH, then check the API is
back within 2 minutes, no committed transaction is lost (compare the ledger's last refs before and after) and
reconciliation is clean. Staging's *Discovery* plan has no standby: the drill needs a two-node cluster for its
duration (a plan change that costs money: the owner decides) or runs on production before launch.

Call: OVH support [OVH SUPPORT CONTRACT]; on-call engineer.
