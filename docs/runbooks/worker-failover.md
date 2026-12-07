# Worker failover (M13 Task 13.4)

The worker runs on two VMs (spec §11.2). Each instance competes for two PostgreSQL session advisory locks
(`cmd/soussabet/main.go`): lock 1 runs the jobs (reconciliation 00:30, rate-limit sweep 03:00, reports hourly,
cash-out code expiry and cashback every minute, the casino catalog every 15 minutes), lock 2 the sports feed's
ingestion (prices, suspensions, settlement). One instance may hold both; the others wait.

`deploy/compose/app.yml` doesn't run the worker yet (only api, cloudflared and the collector): Task 13.1 adds it on
both VMs. Until then nothing below runs in staging or production.

## How it fails over

- The leader holds each lock on a connection of its own and checks it every 2 s (`jobs.Leader`); a check that
  gets no answer within 2 s counts as a lost session. If the session ends, its jobs are cancelled and it waits 5 s
  before trying again ("lost the lead; waiting for it again").
- A waiting instance gets the lock as soon as PostgreSQL ends the old session, and logs "worker leading" or "sports
  ingestion leading". Jobs and settlement are safe to repeat, so a job cut off half-way runs again.
- **A process that dies** (crash, `docker stop`, OOM) closes its connection: the lock frees at once.
- **A VM that dies or drops off the network** sends nothing. Each lock session sets `idle_session_timeout` to 15 s
  (that session only; since 2026-12-02), so PostgreSQL ends it 15 s after the leader's last check and the standby
  takes over: inside 13.4 Step 3's 30 s (`TestSilentLeaderIsReplaced`). A leader stalled over 15 s (a long GC pause,
  a starved VM) loses the lead the same way; its jobs are safe to repeat.

## During

1. Logs: which instance logged "leading" last, and when. Any "lost the lead"?
2. The locks: `SELECT l.objid, a.pid, a.client_addr, a.state, a.state_change FROM pg_locks l JOIN pg_stat_activity a USING (pid) WHERE l.locktype = 'advisory' AND l.granted;`
   (objid 1 = jobs, 2 = ingestion). A session from a dead VM still holding a lock blocks the takeover.
3. Its effects: `FeedSilent` (no ingestion) stops live betting within 60 s, and all betting after 45 s without the
   price bus; `CashbackLate` if the jobs stop past the payout time.

Stop the damage: end the dead session so the standby takes over: `SELECT pg_terminate_backend(<pid>);` (an
administrator login: OVH's `avnadmin`).

## Drill (13.4 Step 3, blocked)

Kill the leader (first `docker kill`, then the VM's network) during the mixed load test: the standby must take over
feed ingestion, settlement and jobs within 30 s. Waits for staging with the worker deployed on two VMs.

Call: on-call engineer.
