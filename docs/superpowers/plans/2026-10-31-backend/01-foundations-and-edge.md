# M1 Foundations · M2 Edge & staging

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** A Go service skeleton with the contract, database plumbing, money types and CI (M1), deployed to a staging environment behind Cloudflare with Tunnel, Access, WAF and observability (M2).
**Architecture / Tech Stack / Global Constraints / Review Focus:** see [00-index.md](00-index.md). **Spec:** §6, §7, §8.1–8.2, §10, §11.

---

## M1 — Foundations

### Task 1.1: Scaffold the module, pin versions, lint

**Files:** Create `backend/go.mod`, `backend/cmd/soussabet/main.go`, `backend/internal/buildinfo/buildinfo.go`, `backend/Makefile`, `backend/.golangci.yml`, `backend/TOOLS.md`, `backend/cmd/soussabet/main_test.go`.
**Interfaces — Produces:** CLI `soussabet <api|worker|migrate|seed|version>`; `buildinfo.Version string` (set by `-ldflags`).

- [ ] **Step 1: Verify at setup and pin.** Look up the current stable Go and PostgreSQL releases and the latest versions of every allowed dependency and tool (sqlc, golang-migrate, oapi-codegen, golangci-lint, govulncheck, gitleaks, testcontainers-go). Record exact versions in `backend/TOOLS.md`; set `go` + `toolchain` in `go.mod` (≥ 1.26).
- [ ] **Step 2: Write the failing test** `TestVersionCommandPrintsVersion`: run `run([]string{"version"}, &out)` → `out.String() == buildinfo.Version + "\n"`, exit code 0; `TestUnknownCommandFails`: `run([]string{"nope"})` → exit code 2 and usage on stderr.
- [ ] **Step 3: Run** `cd backend && go test ./cmd/...` → FAIL (`run` undefined).
- [ ] **Step 4: Implement** `func run(args []string, stdout, stderr io.Writer) int` dispatching subcommands (stubs return 0 with "not implemented" for now except `version`).
- [ ] **Step 5: Lint config.** `.golangci.yml` enables errcheck, govet (shadow), staticcheck, gosec, unused, ineffassign, misspell, unparam, forbidigo with pattern `float(32|64)` scoped to the money packages listed in Global Constraints. `Makefile` targets: `lint`, `test` (`go test -race ./...`), `test-int` (`-tags=integration`), `gen`, `run-api`, `run-worker`, `vuln`.
- [ ] **Step 6: Run** `make lint test` → PASS.
- [ ] **Step 7: Commit** `chore(backend): scaffold module, CLI and lint config`.

### Task 1.2: Configuration

**Files:** Create `backend/internal/config/config.go`, `config_test.go`.
**Interfaces — Produces:** `config.Load(getenv func(string) string) (Config, error)`; `Config{Env string /*dev|staging|prod*/; HTTPAddr string; DatabaseURL Secret; TrustCloudflare bool; Hosts struct{Player, Office, Hooks string}; Access struct{TeamDomain, AUD string}; TurnstileSecret Secret; KeyringFile string; R2 struct{Endpoint, Bucket, AccessKey, SecretKey Secret}; OTLPEndpoint string}`; `type Secret string` whose `String()` returns `"[redacted]"`.

- [ ] **Step 1: Write failing tests** `TestLoadRequiresDatabaseURL` (missing → error mentioning `DATABASE_URL`); `TestProdRequiresTrustCloudflare` (`ENV=prod`, `TRUST_CLOUDFLARE=false` → error); `TestSecretRedacted` (`fmt.Sprint(cfg)` doesn't contain the secret value); `TestHostsRequired` (any of `HOST_PLAYER/HOST_OFFICE/HOST_HOOKS` empty → error).
- [ ] **Step 2: Run** `go test ./internal/config` → FAIL.
- [ ] **Step 3: Implement** with plain `getenv` reads; no config library.
- [ ] **Step 4: Run** → PASS. **Step 5: Commit** `feat(backend): typed configuration`.

### Task 1.3: HTTP server, middleware, host routing

**Files:** Create `backend/internal/httpx/{server.go,middleware.go,clientip.go,hosts.go,problem.go}` + tests.
**Interfaces — Produces:** `httpx.NewServer(cfg config.Config, player, office, hooks http.Handler) *http.Server`; `httpx.ClientIP(r *http.Request) netip.Addr` (value set by middleware); `httpx.WriteProblem(w, status int, code, message string, details any)`; `httpx.RequestID(ctx) string`.

- [ ] **Step 1: Write failing tests:**
  - `TestClientIPIgnoresXForwardedFor` (Review Focus #4): trust on, headers `CF-Connecting-IP: 41.226.10.77`, `X-Forwarded-For: 1.2.3.4` → `41.226.10.77`; trust off → `RemoteAddr` host, both headers ignored.
  - `TestHostRouting`: `Host: office.example.tn` reaches the office handler; `/api/office/x` on the player host → 404 problem `NOT_FOUND`; unknown host → 421.
  - `TestPanicReturnsProblem`: handler panics → 500 `{code:"INTERNAL"}`, no stack in body, logged with request ID.
  - `TestBodyLimit`: 1 MB + 1 byte body → 413.
  - `TestTimeouts`: server has `ReadHeaderTimeout 5s`, `ReadTimeout 15s`, `WriteTimeout 30s`, `IdleTimeout 120s`, `MaxHeaderBytes 16<<10` (SSE handler disables the write deadline per request via `http.ResponseController`).
- [ ] **Step 2: Run** `go test ./internal/httpx` → FAIL.
- [ ] **Step 3: Implement** middleware chain: request ID → recover → client IP → access log (`slog`, no bodies, masked mobile) → body limit → host router. `/healthz` (process up) and `/readyz` (DB ping + settings have no placeholders in prod) on every host.
- [ ] **Step 4: Run** → PASS. **Step 5: Commit** `feat(backend): HTTP server, middleware and host routing`.

### Task 1.4: OpenAPI contract, code generation, frontend schemas

**Files:** Create `backend/api/openapi.yaml`, `backend/api/oapi-codegen.yaml`, `backend/internal/apigen/` (generated), `frontend/scripts/gen-api.mjs` (or the generator's config), `frontend/src/shared/api/generated/` (generated), `frontend/src/shared/api/money.ts`, `frontend/src/shared/api/contract.test.ts`, `backend/internal/httpx/contract_test.go`.
**Interfaces — Produces:** `Problem` schema `{code, message, details?}`; `Session` `{accountId, role ∈ owner|super_admin|admin|player, name, parentName|null}`; `DeviceConflict`; `PasswordResetAccepted` `{reference, createdAt, maskedMobile}`; `Millimes` (integer, int64); `money.ts`: `fromMillimes(m: number): number` (TND), `toMillimes(tnd: number): number` (`Math.round(tnd * 1000)`).

- [ ] **Step 1: Verify at setup:** confirm `oapi-codegen` v2 supports the standard-library `net/http` strict server; pick the frontend generator that emits **Zod 4** schemas from OpenAPI 3.1 (check its docs/changelog; record the choice in `backend/TOOLS.md`).
- [ ] **Step 2: Write the contract** for `GET /api/session`, `POST /api/auth/login`, `POST /api/auth/logout` (204), `POST /api/auth/password-reset-requests` (202) with examples copied from `frontend/src/mocks/handlers.ts` and `db.ts`.
- [ ] **Step 3: Write failing tests:** frontend `contract.test.ts` — the spec's examples parse with the **existing** `sessionSchema`, `deviceConflictSchema` and `passwordResetSchema` from `src/features/auth/api.ts`; `money.ts` round-trips `fromMillimes(toMillimes(1250.5)) === 1250.5` and `toMillimes(0.001) === 1`. Backend `TestProblemMatchesSchema` validates `WriteProblem` output against the `Problem` schema (kin-openapi is allowed as a test-only dependency).
- [ ] **Step 4: Run** `cd frontend && npm test -- contract` and `cd backend && go test ./internal/httpx -run Problem` → FAIL.
- [ ] **Step 5: Implement** `make gen` (backend) and `npm run gen:api` (frontend); CI fails if generated files differ from committed ones.
- [ ] **Step 6: Run** → PASS. **Step 7: Commit** `feat(api): OpenAPI contract and generated types`.

### Task 1.5: Database plumbing and migrations

**Files:** Create `backend/internal/db/{pool.go,tx.go}`, `backend/internal/db/dbtest/dbtest.go`, `backend/migrations/0001_roles.up.sql`/`.down.sql`, `backend/sqlc.yaml`, tests.
**Interfaces — Produces:** `db.Open(ctx, url string) (*pgxpool.Pool, error)` (sets `application_name`, `statement_timeout=5s`, `idle_in_transaction_session_timeout=10s`, pool max from config); `db.WithTx(ctx, pool, opts pgx.TxOptions, fn func(pgx.Tx) error) error` retrying SQLSTATE `40001`/`40P01` up to 3 times with jitter; `dbtest.New(t) *pgxpool.Pool` (testcontainers PostgreSQL at the pinned version, migrated, one template database cloned per test).

- [ ] **Step 1: Write failing tests** (`//go:build integration`): `TestWithTxRetriesSerializationFailure` (fn returns a `40001` error twice then nil → called 3 times, committed); `TestWithTxRollsBackOnError` (insert then error → row absent); `TestMigrationsUpDownUp` (up, down to 0, up again → no error).
- [ ] **Step 2: Run** `make test-int` → FAIL.
- [ ] **Step 3: Implement**; `0001_roles` creates the `app` role (no DDL rights) and the `migrator` role. **Human schema review gate:** label `schema-reviewed` before merge.
- [ ] **Step 4: Run** → PASS. **Step 5: Commit** `feat(backend): database pool, transactions and migrations`.

### Task 1.6: Money, odds and Tunis-day types

**Files:** Create `backend/internal/money/{millimes.go,odds.go,format.go}`, `backend/internal/tunis/day.go` + tests.
**Also produces:** `type tunis.Day struct{ Year int; Month time.Month; Day int }`; `tunis.DayOf(t time.Time) Day` (calendar day in `Africa/Tunis`); `tunis.Bounds(d Day) (start, end time.Time)` (UTC instants of 00:00 that day and the next); `tunis.At(d Day, hhmm string) (time.Time, error)`. Test `TestDayOfLateUTC`: `2026-10-16T23:30:00Z` → `2026-10-17`; `TestBounds`: `Bounds(2026-10-17)` = `2026-10-16T23:00:00Z`…`2026-10-17T23:00:00Z`.
**Interfaces — Produces:** `type Millimes int64`; `type OddsCenti int32`; `ParseOdds(s string) (OddsCenti, error)` ("1.45" → 145, rejects < 1.01 and > 1000.00); `RoundDownOdds(decimal string) OddsCenti` ("1.459" → 145); `Return(stake Millimes, odds []OddsCenti) (Millimes, error)` = ⌊stake × Π odds ÷ 100ⁿ⌋ using `math/big`, error on overflow beyond int64; `BasisPoints(amount Millimes, bp int) Millimes` (⌊amount × bp ÷ 10000⌋); `Format(m Millimes, lang string) string` for SMS: en `1,250.500 TND`, fr `1 250,500 TND`, ar `1.250,500 د.ت`.

- [ ] **Step 1: Write failing tests** with these exact values: `Return(20000, []OddsCenti{145,172}) == 49880`; `Return(1, []OddsCenti{199}) == 1`; `Return(10000, nil)` → error; `BasisPoints(12345, 1000) == 1234`; `RoundDownOdds("2.999") == 299`; `Format(1250500,"en") == "1,250.500 TND"`; overflow case returns `ErrOverflow`. Property test (`rapid`): `Return(s, odds) <= s × Π odds ÷ 100ⁿ` exactly and `>` that minus 1.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS (coverage ≥ 90 %).
- [ ] **Step 5: Commit** `feat(money): millimes, odds and payout rounding`.

### Task 1.7: CI pipeline

**Files:** Create `.github/workflows/backend.yml`, `.github/workflows/frontend.yml`, `.github/dependabot.yml` or `renovate.json`, `.gitleaks.toml`.

- [ ] **Step 1: Backend job:** checkout → setup Go (pinned) → `make lint` → `make test` → `make test-int` (Docker service) → `make vuln` → `gitleaks detect` → generated-code drift check → build image (Task 2.5 adds push/sign).
- [ ] **Step 2: Frontend job:** `npm ci` → `typecheck` → `lint` → `test` → `build` → generated-schema drift check.
- [ ] **Step 3: Verify:** open a PR with a deliberate `float64` in `internal/money` → lint fails; remove it → green.
- [ ] **Step 4: Commit** `ci: backend and frontend pipelines`.

### Task 1.8: Local development environment

**Files:** Create `deploy/compose/dev.yml` (PostgreSQL pinned version, fake providers added by later tasks), `backend/README.md`, `.env.example`.

- [ ] **Step 1:** `make dev` starts PostgreSQL, runs migrations, starts `api` with `ENV=dev`.
- [ ] **Step 2: Verify:** `curl -H 'Host: localhost' http://localhost:8080/readyz` → 200; frontend `npm run dev` with Vite proxy `/api → http://localhost:8080` (add to `vite.config.ts`, keep MSW as an opt-in `VITE_MOCK=1` mode for UI work and tests).
- [ ] **Step 3: Commit** `chore: local dev environment`.

---

## M2 — Edge and staging

### Task 2.1: Threat model

**Files:** Create `docs/security/threat-model.md`.

- [ ] **Step 1:** STRIDE per trust boundary (browser ↔ edge, edge ↔ origin, origin ↔ DB, providers → hooks, staff → office), assets (money, PII, sessions, settings), abuse cases from spec §10.1 and §14, and the control that answers each (task reference). Every "accepted risk" names who accepted it.
- [ ] **Step 2: Review** with the user; record decisions. **Step 3: Commit** `docs(security): threat model`.

### Task 2.2: Cloudflare as code (zone, Tunnel, Access, WAF, rate limits, Turnstile, R2)

**Files:** Create `deploy/terraform/cloudflare/{main.tf,variables.tf,zone.tf,tunnel.tf,access.tf,waf.tf,ratelimit.tf,turnstile.tf,r2.tf,outputs.tf}`, `deploy/terraform/cloudflare/envs/{staging,prod}.tfvars`, `deploy/smoke/edge.sh`.
**Blocked by:** O16 (geo), O18 (domain, staff identity), O19 (plan). Use staging placeholders until answered.

- [ ] **Step 1: Verify at setup** (record in PR): WAF managed rules and Super Bot Fight Mode on the chosen plan; Access seat pricing for the expected staff count; R2 EU jurisdiction endpoint and bucket creation; current Terraform provider resource names.
- [ ] **Step 2: Zone:** SSL/TLS mode for Tunnel origins, minimum TLS 1.2, TLS 1.3 on, HSTS (`max-age=31536000; includeSubDomains`), Always Use HTTPS.
- [ ] **Step 3: Tunnel** (remotely managed) with ingress rules for `[DOMAIN]` (`/api/*`), `office.[DOMAIN]`, `hooks.[DOMAIN]` → `http://api:8080`, catch-all `http_status:404`; proxied DNS records.
- [ ] **Step 4: Access:** application for `office.[DOMAIN]` (policy: listed staff identities; session duration 12 h); application for SSH to the VMs. Output the AUD tags and team domain for `config.Access`.
- [ ] **Step 5: WAF:** managed rules on; custom rules: hooks host blocks any IP not in `var.provider_ip_ranges` (empty list = block all until providers exist); only GET/HEAD outside `/api/*` and `/hooks/*`; geo rule placeholder (O16).
- [ ] **Step 6: Rate limiting (Business, 5 rules):** (1) `/api/auth/*` per IP-with-NAT 60/min → block 10 min; (2) `/api/signup/*` + `/api/auth/password-reset-requests` per IP-with-NAT 20/10 min → block 1 h; (3) `/api/*` player host 1200/min → challenge; (4) `/api/office/*` 600/min → block 10 min; (5) hooks host 6000/min → block 1 min. Values are Recommended (confirm) and tuned after load tests (13.2).
- [ ] **Step 7: Turnstile** widget for `[DOMAIN]` (managed mode); secret to `sops`.
- [ ] **Step 8: R2:** buckets `uploads` and `backups` in the EU jurisdiction; `uploads` private with CORS for presigned PUT from `[DOMAIN]`, lifecycle: delete `rejected/` after 30 days; `backups` lifecycle 90 days.
- [ ] **Step 9: Verify:** `terraform validate && terraform plan -var-file=envs/staging.tfvars` clean; after apply, `deploy/smoke/edge.sh staging` checks: HSTS present; `office` without Access → redirect to the Access login; hooks from a non-allowlisted IP → 403; origin VM public IP has no open TCP ports.
- [ ] **Step 10: Commit** `feat(edge): Cloudflare zone, tunnel, access, WAF and rate limits`.

### Task 2.3: SPA on Workers Static Assets

**Files:** Create `frontend/cloudflare.config.ts` or the config file the `cf` CLI expects (per the Cloudflare skill; no Wrangler file), `frontend/public/_headers` (if supported), `frontend/src/fonts/*` + `@font-face` in `index.css`; modify `frontend/index.html` (remove Google Fonts links).

- [ ] **Step 1: Verify at setup:** (a) `_headers` support on Workers Static Assets, else plan Response Header Transform Rules in Terraform; (b) how `/api/*` reaches the Tunnel origin — a Worker route exclusion for `/api/*`, or `run_worker_first: ["/api/*"]` with a pass-through `fetch(request)`; (c) the `cf` commands for deploy (`cf cli search "deploy static assets"`).
- [ ] **Step 2:** SPA mode (`not_found_handling: "single-page-application"`); caching: hashed `/assets/*` `Cache-Control: public, max-age=31536000, immutable`; `index.html` `no-cache`.
- [ ] **Step 3: Security headers** exactly as spec §10.3 (CSP with `[aggregator …]` placeholders as empty until M10).
- [ ] **Step 4: Self-host fonts** (Big Shoulders 700–900, Barlow 400–800, Cairo 400–900, `font-display: swap`) so `font-src 'self'` works; check EN/FR/AR pages render unchanged.
- [ ] **Step 5: Verify:** `deploy/smoke/edge.sh staging` also checks deep-link refresh (`/account/verification`) → 200 HTML, `GET /api/session` → JSON from Go, CSP header present, no console CSP violations on Home, Casino and Login (Playwright smoke).
- [ ] **Step 6: Commit** `feat(frontend): deploy on Workers Static Assets with security headers`.

### Task 2.4: VMs and database (staging first)

**Files:** Create `deploy/ansible/{inventory/staging.yml,site.yml,roles/base,roles/docker,roles/cloudflared,roles/otel}`.
**Blocked by:** O19 (vendor) — R3 default candidate.

- [ ] **Step 1: Verify at setup:** the vendor's managed PostgreSQL offers primary + standby, point-in-time recovery, private networking and TLS; pin the PostgreSQL major. Also check (M1 review): the migration user has CREATEROLE and owns the database (migration `0001_roles` creates roles and revokes on schema `public`). *Superseded in M2:* `deploy/db/bootstrap.sql` creates the roles first, so the migration user only owns the database (ledger, Task 2.4). **Staging and production must be separate PostgreSQL servers**: roles are server-wide, so a shared server would give a staging login in `app` the same rights on production tables.
- [ ] **Step 2: base role:** Debian stable, unattended security upgrades, nftables default-drop inbound (allow private network only), time sync, journald limits, no password SSH; SSH reachable only through Access (Task 2.2 Step 4).
- [ ] **Step 3: cloudflared role:** one replica per app VM for the same tunnel; outbound 7844 allowed.
- [ ] **Step 4: Database:** managed instance in the private network; `app` and `migrator` users; `pg_stat_statements`; backups + PITR 30 days (staging 7).
- [ ] **Step 5: Verify:** `ansible-playbook site.yml --check` clean; external port scan of each VM → no open ports; `psql` from the VM over the private network with TLS works, from the internet doesn't.
- [ ] **Step 6: Commit** `feat(infra): staging VMs and database`.

### Task 2.5: Build, sign and deploy

**Files:** Create `backend/Dockerfile`, `deploy/compose/app.yml`, `deploy/scripts/{deploy.sh,rollback.sh}`, `deploy/secrets/staging.enc.yaml` (sops), `.sops.yaml`; extend `.github/workflows/backend.yml`.

- [ ] **Step 1:** Multi-stage Dockerfile: build with `-trimpath -ldflags "-s -w -X …buildinfo.Version=$GIT_SHA"`, `CGO_ENABLED=0`; runtime distroless static non-root (verify and pin the tag); read-only root FS; `time/tzdata` imported in `main.go`.
- [ ] **Step 2:** CI on `main`: build → SBOM → push to the registry → sign → run `soussabet migrate up` as a one-off container → rolling deploy VM by VM (`docker compose pull && up -d`, wait for `/readyz`) → smoke script. Production job identical behind manual approval.
- [ ] **Step 3:** Secrets decrypted by CI with the `age` key into a tmpfs file on each VM, mounted read-only.
- [ ] **Step 3b (M1 review):** the api's port must be reachable **only by cloudflared**: same Docker network, port never published, not listening on the private network. Anything else that can reach :8080 could send a fake `CF-Connecting-IP` (the API trusts it when `TRUST_CLOUDFLARE=true`). The smoke script checks that :8080 isn't reachable from the other VMs.
- [ ] **Step 4: Verify:** a deploy of the skeleton answers `/readyz` 200 through `https://staging.[DOMAIN]/api/...`; `rollback.sh <previous-tag>` restores the previous version in under 5 minutes.
- [ ] **Step 5: Commit** `feat(deploy): signed images and rolling deploys`.

### Task 2.6: Observability baseline

**Files:** Create `backend/internal/telemetry/telemetry.go` + test; `deploy/ansible/roles/otel` config; dashboards and alert rules as files in `deploy/observability/`.
**Interfaces — Produces:** `telemetry.Init(ctx, cfg) (shutdown func(context.Context) error, error)`; HTTP middleware spans; pgx tracer; metrics `http_server_duration`, `db_pool_*`.

- [ ] **Step 1: Failing test** `TestMetricsRecorded`: one request through the server → an in-memory exporter has a span named after the route pattern and a duration metric with `http.route`.
- [ ] **Step 2: Implement**; logs as JSON to stdout, collected by the OTel collector, shipped to the EU backend chosen with the user.
- [ ] **Step 3:** Alerts from spec §11.5 that exist at this stage (5xx rate, readiness, tunnel replicas, DB replication lag, backup failure).
- [ ] **Step 4: Verify** on staging: dashboard shows traffic from the smoke script; a forced `/readyz` failure pages.
- [ ] **Step 5: Commit** `feat(telemetry): traces, metrics, dashboards and alerts`.
