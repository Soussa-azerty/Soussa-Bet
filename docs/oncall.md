# On-call (M13 Task 13.5 Step 4)

Names, channels and the rota are placeholders until the team exists (filled in with the owner before go-live,
Task 13.7's checklist: "on-call staffed").

## Who

| Role | Who | Reach |
| --- | --- | --- |
| Primary on-call engineer (this week) | [ONCALL PRIMARY] | [PAGING CHANNEL] |
| Secondary engineer | [ONCALL SECONDARY] | [PAGING CHANNEL] |
| Owner (money, players, the licence) | [OWNER NAME] | [OWNER PHONE] |
| Super admins (counters) | [SUPER ADMIN NAMES] | [SUPER ADMIN PHONES] |

Rota: [ROTA] (one week each, handed over on [HANDOVER DAY] with a note of open issues).

## Pages

- Grafana Cloud alerting (`deploy/observability/alerts.yaml`, every rule has `severity: page`) sends to
  [PAGING CHANNEL], which calls the primary.
- Acknowledge within 15 minutes, any hour. Not acknowledged in 15 minutes → the secondary; in 30 → the owner.
- Each alert's first checks: [docs/runbooks/alerts.md](runbooks/alerts.md). Running an incident:
  [docs/runbooks/incident.md](runbooks/incident.md).

## Escalation to the owner

Call the owner at once, any hour, for:

- money wrong or at risk: `LedgerReconcileMismatch`, `PaymentFlagged`, a suspected guessed or colluded cash-out
  ([counter-fraud.md](runbooks/counter-fraud.md));
- the whole site down for more than 15 minutes (`ApiNotReporting`), or a ransom note ([ddos.md](runbooks/ddos.md));
- personal data exposed;
- any decision to restore the database to a past point ([restore.md](runbooks/restore.md)) or to pause a counter.

Otherwise, the next morning, in [INCIDENT CHANNEL].

## Providers

| Provider | Support |
| --- | --- |
| Odds feed (O3) | [FEED PROVIDER SUPPORT] |
| Game aggregator (O4) | [AGGREGATOR SUPPORT] |
| Payments and SMS (O5) | [PAYMENT PROVIDER SUPPORT], [SMS PROVIDER SUPPORT] |
| OVHcloud (database, VMs) | [OVH SUPPORT CONTRACT] |
| Cloudflare (edge, Access, R2) | [CLOUDFLARE SUPPORT] |

## Runbooks

[alerts](runbooks/alerts.md) · [incident](runbooks/incident.md) ·
[reconciliation mismatch](runbooks/reconciliation-mismatch.md) · [counter fraud](runbooks/counter-fraud.md) ·
[DDoS](runbooks/ddos.md) · [data requests](runbooks/data-requests.md) · [deploy rollback](runbooks/deploy-rollback.md) ·
[database failover](runbooks/db-failover.md) · [restore](runbooks/restore.md) ·
[worker failover](runbooks/worker-failover.md) · [provider outages](runbooks/provider-outage.md)
