# M13 Hardening and launch

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Production built, measured, attacked, restored and documented, then one launch (D12) with every [PLACEHOLDER] filled.
**Global Constraints / Review Focus:** [00-index.md](00-index.md). **Spec:** §10, §11, §12, §14, §15.
**Starts when:** M1–M12 are complete on staging, and Open decisions O1–O5, O18 and O19 are answered.

### Task 13.1: Production environment

**Files:** Create `deploy/terraform/cloudflare/envs/prod.tfvars`, `deploy/ansible/inventory/prod.yml`, `deploy/secrets/prod.enc.yaml`; runbook `docs/runbooks/key-rotation.md`. **Blocked by:** O2, O18, O19.

- [ ] **Step 1:** Apply Terraform and Ansible for production (same code as staging, production values): 2 app VMs + cloudflared replicas, workers, managed PostgreSQL (primary + standby, PITR 30 days), R2 buckets, Access apps with the real staff identities.
- [ ] **Step 2:** Generate production keys (keyring root, blind-index key, pepper, cookie and HMAC keys, `age` deploy key) with two people present; store the recovery copy offline; document rotation.
- [ ] **Step 3: Verify:** `deploy/smoke/edge.sh prod` passes; no inbound ports on any VM; the database refuses non-TLS and non-private connections; `/readyz` fails (placeholders not yet set — expected until 13.6).
- [ ] **Step 4: Commit** `feat(infra): production environment`.

### Task 13.2: Load and soak tests

**Files:** Create `deploy/load/{login.js,bets.js,wallet-callbacks.js,sse.js,counter.js,mixed.js}` (k6), `docs/perf/results-<date>.md`.

- [ ] **Step 1:** Scenarios against staging at production size, targets from spec §11.4: login spike (1,000 logins/min), 200 bets/s with 20 % live, 2,000 wallet callbacks/s, 10,000 SSE connections with 500 price changes/s, counter flows, a 4-hour mixed soak.
- [ ] **Step 2: Pass criteria:** p99 within targets, 0 % 5xx from the origin, no ledger reconciliation mismatch afterwards, no connection-pool exhaustion, memory flat over the soak.
- [ ] **Step 3: Decide the price bus (R4):** if `NOTIFY` latency or throughput misses the price target, implement the NATS `prices.Bus` and rerun.
- [ ] **Step 4:** Tune the Cloudflare rate-limit thresholds (Task 2.2 Step 6) from the observed per-IP rates behind carrier NAT. **Step 5: Commit** `test(perf): load tests and results`.

### Task 13.3: Security verification

**Files:** Create `backend/internal/authz/matrix_test.go`, `docs/security/pentest-<date>.md`.

- [ ] **Step 1: Authorization matrix test:** for every route in `openapi.yaml` × every role (anonymous, player, other player, admin, other counter's admin, SA, other SA, owner) assert the expected status (200/201/204, 401, 403 or 404). The test fails if a route exists without a matrix row.
- [ ] **Step 2:** `gosec`, `govulncheck`, `gitleaks` clean; OWASP ZAP baseline scan of staging with an authenticated player and staff session → no high findings.
- [ ] **Step 3:** External penetration test (web, API, provider hooks, counter flows, Cloudflare config); fix and retest every high/medium finding.
- [ ] **Step 4: Verify** the threat model (Task 2.1): every threat has a tested control or a named accepted risk.
- [ ] **Step 5: Commit** `test(security): authorization matrix and pentest fixes`.

### Task 13.4: Resilience drills

**Files:** Create `docs/runbooks/{db-failover.md,restore.md,provider-outage.md,worker-failover.md}`, `docs/drills/<date>.md`.

- [ ] **Step 1:** Database failover on staging during the mixed load test → API recovers within 2 min; no lost committed transactions; reconciliation clean.
- [ ] **Step 2:** Point-in-time restore of production-size data into a scratch instance → reconciliation clean; record time (must be ≤ RTO 2 h).
- [ ] **Step 3:** Kill the leader worker → the standby takes over feed ingestion, settlement and jobs within 30 s.
- [ ] **Step 4:** Remove one Tunnel replica → traffic continues; alert fires.
- [ ] **Step 5:** Provider outages with the fakes: feed silent (markets suspend), aggregator down (launch 503, rounds settle on recovery), payment webhooks delayed (deposits pending, then credited once), SMS down (counter cash-out unavailable message).
- [ ] **Step 6: Commit** `docs(ops): resilience drills and runbooks`.

### Task 13.5: Runbooks and on-call

**Files:** Create `docs/runbooks/{incident.md,reconciliation-mismatch.md,counter-fraud.md,ddos.md,data-requests.md,deploy-rollback.md}`, `docs/oncall.md`.

- [ ] **Step 1:** One page per alert from spec §11.5: what it means, first three checks, how to stop the damage, who to call.
- [ ] **Step 2:** Counter fraud: code lockouts, unusual cash-out patterns per counter, pausing a counter, freezing a player.
- [ ] **Step 3:** DDoS: Cloudflare Under Attack mode, tightening rate limits, Waiting Room option (verify plan), communication.
- [ ] **Step 4:** On-call rota, paging channel, escalation to the owner. **Step 5: Commit** `docs(ops): runbooks and on-call`.

### Task 13.6: Production data and settings

**Files:** Create `docs/launch/settings-sheet.md`.

- [ ] **Step 1:** With the owner, fill every placeholder in settings: cashback `[X]%` and `[TIME]`, products; daily cash-out limit `[AMOUNT]`; code validity `[N]` hours; max stake, max payout, live delay, cash-out margin (O13); verification deadline (O9); SMS caps; password-reset mode (O6); RTP guardrails.
- [ ] **Step 2:** Create the production tree: owner account (TOTP enrolled), super admins and counters (via the API, opening funds through the ledger), staff identities in Access.
- [ ] **Step 3: Verify:** `/readyz` 200 in production (no placeholders left); `Reconcile` clean; settings history shows who set each value.
- [ ] **Step 4: Commit** `docs(launch): production settings sheet`.

### Task 13.7: Go-live

**Files:** Create `docs/launch/checklist.md`, `docs/launch/post-launch.md`. **Blocked by:** O1 (licence, regulator, responsible-gambling and AML/KYC rules — including whether the "no ID checks" decision is lawful).

- [ ] **Step 1: Checklist** (all must be ticked by the owner): licence and regulator text in place of `[LICENCE NUMBER & REGULATOR]`; Terms, Privacy and Help legal text supplied; providers in production mode with production keys; real-provider contract suites pass; load, security and drill results accepted; backups verified; on-call staffed; rollback rehearsed.
- [ ] **Step 2: Cutover:** freeze deploys; final staging rehearsal of the whole journey (sign-up → deposit → bet → settlement → cashback → cash-out code at the counter); open DNS for `[DOMAIN]`; watch dashboards for 2 hours with the team.
- [ ] **Step 3: First week:** daily reconciliation review, rate-limit and WAF false-positive review, provider latency review, player support issues triaged; record decisions in `docs/launch/post-launch.md`.
- [ ] **Step 4: Commit** `docs(launch): go-live checklist and post-launch review`.
