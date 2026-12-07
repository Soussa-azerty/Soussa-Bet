# Alerts: one section per page (M13 Task 13.5 Step 1, spec §11.5)

Each section: what the alert means, the first three checks, how to stop the damage, who to call. Section names are
the `alert:` names in `deploy/observability/alerts.yaml`; the last five alerts in spec §11.5 have no rule yet and
say what signal exists today. Who's on call and where pages go: [oncall.md](../oncall.md). Before acting on money,
read [incident.md](incident.md).

Logs are in Grafana Cloud (OTLP; the `job` label is the service); a "log line" below is the exact message to search
for. Tables named below are read with `psql` from an app VM (SSH through Cloudflare Access; the database is private).
There's no read-only database role yet: create one before launch ([READ-ONLY DB ROLE]) so on-call reads can't write.

## Api5xxRate

More than 1 % of API requests answered 5xx for 5 minutes on one service.

1. Dashboard: which routes fail (`http_server_request_duration_seconds` by route and status). One route or all?
2. All routes: is the database reachable (`ApiNotReady` usually fires too)? See [db-failover.md](db-failover.md).
3. One route: its error logs (request IDs); a provider behind it? See [provider-outage.md](provider-outage.md).

Stop the damage: a bad deploy → [deploy-rollback.md](deploy-rollback.md). Money routes are idempotent
(`Idempotency-Key`), so players' retries after the fix don't double-spend.
Call: on-call engineer; the owner if money routes (bets, deposits, withdrawals, counter) fail for more than 15 minutes.

## ApiNotReady

An api instance fails its readiness checks (`soussabet_ready` < 1 for 2 minutes): its database, or its settings
still holding placeholders (expected in production until Task 13.6).

1. Which instance; are both failing (then it's shared: the database, or a deploy)?
2. The instance's logs for the failing check.
3. The database: [db-failover.md](db-failover.md).

Stop the damage: the tunnel sends traffic to every connected replica whatever the api's readiness, so stop the bad
instance's cloudflared on its VM and the other VM takes all traffic; then fix or roll back.
Call: on-call engineer.

## ApiInstanceMissing

Fewer than 2 api instances report for 5 minutes: a VM, its api container or its telemetry is down.

1. The VM: reachable over SSH through Access? `docker ps` shows `soussabet-api-1` running?
2. The other instance: is it carrying the load (5xx, latency)?
3. A deploy in progress? (`deploy.sh` takes one VM out at a time.)

Stop the damage: one instance carries launch load; restart the container or redeploy the VM's current image.
Call: on-call engineer.

## ApiNotReporting

No api instance reports at all for 5 minutes: the whole API is down, or telemetry is (collector, Grafana Cloud).

1. Open the site: does `/api/...` answer? If yes, it's telemetry: check the collector.
2. If not: both VMs, the database, Cloudflare (its status page), the tunnel (`TunnelReplicasLow`).
3. A deploy or migration that just ran?

Stop the damage: [deploy-rollback.md](deploy-rollback.md) if a deploy caused it; otherwise [incident.md](incident.md).
Call: on-call engineer and the owner at once (players can't play or withdraw).

## TunnelReplicasLow

Fewer than 2 cloudflared replicas connected for 5 minutes: one VM no longer receives traffic.

1. Which replica: `docker ps` and the `cloudflared` container's logs on the VM.
2. Cloudflare's status page (an edge problem shows on every replica).
3. The tunnel token in `deploy/secrets/<env>.enc.yaml`: unchanged?

Stop the damage: none needed while one replica remains (traffic goes to it); restore the second before the next
deploy, which stops replicas one at a time.
Call: on-call engineer.

## LedgerReconcileMismatch

The daily reconciliation (00:30 Tunis, yesterday's books) found a wallet, transaction or wallet-day that doesn't add
up. Money may be wrong: [reconciliation-mismatch.md](reconciliation-mismatch.md).

## CashOutCodeLockout

A counter's code checks locked after 5 wrong cash-out codes in 10 minutes (a 15-minute lock): someone may be
guessing codes. [counter-fraud.md](counter-fraud.md).

## CashbackLate

The latest day's cashback isn't paid 30 minutes after its payout time: the worker is down, the job keeps failing, or
a run is stuck (its `cashback_runs` row still `running`).

1. The worker's logs: "worker leading" recently? "job failed" with job cashback?
2. `cashback_runs`: the latest day's status.
3. Is any worker leading? [worker-failover.md](worker-failover.md).

Stop the damage: nothing pays twice (a run picks up where it stopped). Tell support that players may ask.
Call: on-call engineer; the owner if it isn't paid within 2 hours (players notice).

## PaymentFlagged

A provider's verified event contradicts its payment (another amount or reference, or a payout reported both paid and
failed). No money moved; the payment waits, flagged.

1. The `payments` row (its flag) and its `payment_events`.
2. The provider's dashboard for the same reference.
3. Others flagged in the last hour (a provider bug, or someone probing the hooks)?

Stop the damage: nothing moves while it's flagged. There's no owner route to settle a flagged payment yet (docs/MISSING.md,
"Known shortcuts"): an engineer corrects it through the ledger, with the owner's written decision.
Call: the owner (decides) and the payment provider's support [PAYMENT PROVIDER SUPPORT].

## FeedSilent (no rule yet)

The odds feed sent nothing, not even keepalives, for 60 s: live markets are suspended, no bets on stale prices.
Signal today: the worker's Error log line `sports feed silent; live markets suspended`. A rule waits for a metric or
a Grafana log alert on that line. [provider-outage.md](provider-outage.md), "Odds feed".

## SettlementBacklog (no rule yet)

A market's result has waited more than 5 minutes to settle: settlement keeps failing (it retries every 15 s).
Signal today: the worker's Error log line `sports settlement failed; retrying` (Warn for the first 5 minutes), with
the market and version.

1. The error on that line: the database, or one market's data?
2. Is ingestion still sending prices (bets still taken)?
3. `settlement_events` for that market: the last version applied.

Stop the damage: bets stay open until settled (no money lost; players wait). A stuck market needs an engineer.
Call: on-call engineer; the owner if winners wait more than an hour.

## SmsDeadLetters (no rule yet)

SMS the provider refused 8 times are given up (`sms_messages.status = 'dead'`): an OTP, a cash-out code or a new
password never reached a player. While a queued SMS has failed 3 times the provider counts as down, and counter
cash-outs answer PROVIDER_UNAVAILABLE.
Signal today: `SELECT count(*), max(last_error) FROM sms_messages WHERE status = 'dead' AND created_at > now() - interval '1 hour'`.
[provider-outage.md](provider-outage.md), "SMS".

## DatabaseReplicationLag (no rule yet)

The standby is more than 30 s behind the primary: a failover now would lose those seconds (RPO 5 minutes). The metric
comes from OVH's Prometheus endpoint on the production plan; its name is set once it exists (alerts.yaml's header).

1. OVH control panel: the cluster's state, and any maintenance.
2. A write burst (a load test, a big settlement)?
3. The primary's disk and CPU.

Stop the damage: no planned failover or maintenance until it catches up. Call: OVH support [OVH SUPPORT CONTRACT].

## BackupFailed (no rule yet)

The daily `age`-encrypted dump to the R2 backups bucket didn't complete. The dump job is part of Task 13.1 and
doesn't exist yet; OVH's point-in-time recovery (14 days) covers the database meanwhile.

1. The job's log; the newest object in the `backups-<env>` bucket.
2. The `age` recipient and the R2 keys in the sops file.
3. Disk space where the dump is written.

Stop the damage: run the dump by hand the same day; two missed days in a row → tell the owner.
Call: on-call engineer.
