# [BRAND] Backend Implementation Plan — Index

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the Go + PostgreSQL backend, the Cloudflare edge and the infrastructure for the [BRAND] betting and casino product, and wire the existing frontend to it, ready for one production launch.

**Architecture:** One Go binary run as `api` (HTTP + SSE) and `worker` (feed, settlement, jobs, outbox) behind Cloudflare (Workers Static Assets for the SPA, WAF, rate limits, Turnstile, Access, Tunnel). PostgreSQL is the system of record: a double-entry ledger in integer millimes, sessions, rate limits and idempotency. Providers (odds feed, game aggregator, payment gateway, SMS) sit behind interfaces with fake implementations until they're chosen.

**Tech Stack:** Go (floor 1.26), `net/http`, `oapi-codegen` v2, `pgx/v5`, `sqlc`, `golang-migrate`, PostgreSQL (floor 17), `testcontainers-go`, `rapid`, OpenTelemetry, Cloudflare (Terraform + `cf` CLI), Ansible, Docker, GitHub Actions; frontend React 19 + TanStack Query + Zod 4 (existing).

**Spec:** `docs/superpowers/specs/2026-10-31-backend-description.md` (read it first; its §2 overrides `Screens.md`).

## Plan files (one per milestone group, each ends in working, tested software)

| File | Milestones | Tasks |
| --- | --- | --- |
| [01-foundations-and-edge.md](01-foundations-and-edge.md) | M1 Foundations · M2 Edge & staging | 1.1–1.8, 2.1–2.6 |
| [02-money-and-identity.md](02-money-and-identity.md) | M3 Money core · M4 Identity | 3.1–3.7, 4.1–4.12 |
| [03-back-office-and-counter.md](03-back-office-and-counter.md) | M5 Back office · M6 Counter | 5.1–5.9, 6.1–6.7 |
| [04-player-cashback-payments.md](04-player-cashback-payments.md) | M7 Player account · M8 Cashback · M9 Payments | 7.1–7.8, 8.1–8.4, 9.1–9.5 |
| [05-casino-sports-promotions.md](05-casino-sports-promotions.md) | M10 Casino · M11 Sports · M12 Promotions | 10.1–10.8, 11.1–11.8, 12.1–12.2 |
| [06-launch.md](06-launch.md) | M13 Hardening & launch | 13.1–13.7 |

**Order:** M1 → M2 (staging live by the end of M2) → M3 → M4 → M5 → M6 → M7 → M8 → M9; M10 and M11 can run in parallel after M7 (they need the ledger, sessions and `safer.Check`), alongside M8–M9; M12 after M7; M13 last. Each milestone ends by wiring its frontend screens, so staging always runs the real product end to end.

## Global Constraints

Every task's requirements include these. Values are exact.

- **Repo layout:** backend in `backend/` (Go module `soussabet/backend`); infra in `deploy/`; contract in `backend/api/openapi.yaml`; plans and spec in `docs/superpowers/`.
- **Versions:** Go ≥ 1.26 and PostgreSQL ≥ 17; Task 1.1 pins the exact versions of Go, PostgreSQL and every tool in `backend/TOOLS.md` and CI. No other version may be assumed.
- **Dependencies:** standard library first. Allowed without discussion: `pgx/v5`, `sqlc`, `golang-migrate/v4`, `oapi-codegen/v2`, `golang.org/x/crypto`, `pquerna/otp`, `coreos/go-oidc/v3`, `aws-sdk-go-v2` (s3, presign), OpenTelemetry Go, `testcontainers-go`, `pgregory.net/rapid`. Anything else needs a one-line justification in the PR. No ORM, no web framework.
- **Money:** `money.Millimes` (`int64`) everywhere; JSON field names end in `Millimes`; payouts and percentages round **down**; percentages in basis points. `float32`/`float64` are forbidden in `internal/money`, `ledger`, `cashback`, `cashout`, `counter`, `payments`, `casino`, `sports` (golangci `forbidigo`). The frontend converts only in `frontend/src/shared/api/money.ts`.
- **Odds:** `money.OddsCenti` (`int32`, hundredths); JSON string with 2 decimals + integer `priceVersion`; rounded down at ingest.
- **Time:** JSON RFC 3339 with offset (UTC). Business days, drawer days, cashback days and report periods use `Africa/Tunis`; binaries embed `time/tzdata`.
- **Errors:** body `{ code, message, details }`; codes and statuses exactly as spec §8.2.
- **Cookies:** `__Host-sb_sess`, `__Host-sb_dev`: `HttpOnly; Secure; SameSite=Strict; Path=/`.
- **Idempotency:** every money-moving POST/PUT/DELETE requires `Idempotency-Key` (UUID).
- **Client IP:** `CF-Connecting-IP` only when `TRUST_CLOUDFLARE=true`; otherwise the connection address. Never `X-Forwarded-For`.
- **Hosts:** `[DOMAIN]` (players), `office.[DOMAIN]` (staff, Access), `hooks.[DOMAIN]` (providers) — Decided 2026-10-31; host names come from config, never hard-coded. **Edge:** Cloudflare Business. **Hosting:** OVHcloud France (Decided 2026-10-31).
- **Execution:** Native (the user chose it 2026-10-31): one implementer works through the tasks in order, then one fresh reviewer checks the whole branch.
- **Data rules:** no CIN or ID numbers stored anywhere; PII (mobile, email, date of birth, address) encrypted in the app; mobile looked up by blind index; SMS only to `+216` numbers; texts in EN/FR/AR.
- **Database rules:** SQL in `.sql` files compiled by sqlc; parameterized only; no row-level security, triggers, views or stored procedures; the app role can't UPDATE/DELETE ledger, audit or sign-in tables; **every migration needs a human schema review before merge** (PR label `schema-reviewed`); migrations are expand/contract.
- **Placeholders** (`[BRAND]`, `[DOMAIN]`, `[X]%`, `[TIME]`, `[N]`, `[AMOUNT]`, `[Provider]`, …) are kept; settings holding a placeholder fail the production readiness check. Never invent provider names, licence numbers or odds.
- **Quality gates (CI must pass):** `gofmt`, `golangci-lint run`, `go test -race ./...`, integration tests on real PostgreSQL (testcontainers), `govulncheck ./...`, `gitleaks`; coverage ≥ 90 % in `money`, `ledger`, `cashback`, `cashout`, `counter`, `sports/settlement`, `casino/wallet`. Frontend: the existing `npm run typecheck`, `lint`, `test`, `build`.
- **Frontend conventions:** follow docs/architecture.md "Conventions"; typed amounts read with `f.parse`; every new string in EN, FR and AR; keep the existing `apiRequest` (Zod-validated) path.
- **Commits:** one per "Commit" step, Conventional Commits, ending with the session's attribution line. The user commits and pushes themselves unless they say otherwise; executors ask before committing.

## Review Focus

The five conditions most likely to bite real users that the spec implies but doesn't spell out. Each has its test in the owning task.

1. **Two money operations on the same wallet at the same instant** (double tap, two tabs, a game debit during a bet) never overdraw, and exactly the affordable ones succeed. → `TestConcurrentDebitsNeverOverdraw` (3.3), `TestConcurrentBetsNeverOverdraw` (11.5), `TestConcurrentDebitsSamePlayer` (10.5).
2. **Provider retries and out-of-order messages** (duplicate debit, rollback before its debit, a payment webhook delivered twice) are applied exactly once. → `TestDuplicateDebitAppliedOnce`, `TestRollbackBeforeDebitRefusesLateDebit` (10.5), `TestDuplicateWebhookCreditsOnce` (9.3).
3. **The Tunis day boundary** (23:00–24:00 UTC is already the next day in Tunis) for cashback, drawers and reports. → `TestCashbackUsesTunisDay` (8.2), `TestDrawerDayIsTunisDay` (6.3), `TestReportPeriodTunis` (5.7).
4. **Client IP handling:** a spoofed `X-Forwarded-For` is ignored, and a real IP change (carrier NAT) signs the user out with a clear `IP_CHANGED` reason instead of a silent loop. → `TestClientIPIgnoresXForwardedFor` (1.3), `TestIPChangeEndsSessionWithReason` (4.8), frontend `shows the IP-changed message` (4.12).
5. **A result correction after the player withdrew the winnings** books a debt, never a negative cash balance, blocks withdrawals until repaid, and the next credit repays it first. → `TestResettlementAfterWithdrawalBooksDebt` (11.6), `TestCreditRepaysDebtFirst` (3.4), `TestWithdrawRefusedWhileDebt` (6.4).

## Screen coverage (every route in `frontend/src/app/router.tsx`)

| Route | Endpoints | Task |
| --- | --- | --- |
| `/login` | `POST /api/auth/login`, `/auth/totp`, `/auth/password`, `/auth/device-takeover`, `GET /api/session` | 4.8–4.10, 4.12 |
| `/forgot-password` | `POST /api/auth/password-reset-requests` | 4.10, 4.12 |
| `/signup`, `/signup/details`, `/signup/verify` | `/api/signup/mobile-challenges*`, `GET /api/counters`, `POST /api/signup` | 7.2, 7.8 |
| `/` (Home) | `GET /api/events?featured=true`, `GET /api/games?featured=true`, `GET /api/promotions` | 10.3, 11.4, 12.2 |
| `/sports`, `/in-play` | `GET /api/sports`, `GET /api/events`, `GET /api/events/{id}`, SSE | 11.4, 11.8 |
| `/casino`, `/live-casino` (virtuals dropped, O14) | `GET /api/games` | 10.3, 10.8 |
| `/games/:slug` | `GET /api/games/{slug}`, `POST …/launch`, `POST …/demo-time` (demo limit, 2026-11-25) | 10.4, 10.8 |
| `/promotions` | `GET /api/promotions`, `POST …/opt-in` | 12.2 |
| `/terms`, `/privacy`, `/help` | static (legal text: Open) | — |
| `/my-bets` | `GET /api/bets`, `POST /api/bets/{ref}/cash-out`, SSE | 11.5–11.8 |
| `/wallet` (deposit) | `POST /api/deposits`, `GET /api/deposits/{ref}`, `GET /api/wallet` | 9.3, 9.5 |
| `/wallet/withdraw` | `POST /api/withdrawals`, `POST /api/cash-out-codes`, `GET /api/cashback/status` | 6.5, 8.4, 9.4, 9.5 |
| `/wallet/cash-out-code` | `GET /api/cash-out-codes/current`, `…/resend`, `DELETE …` | 6.5, 6.7 |
| `/account` (menu) | `GET /api/me`, `GET /api/wallet`, `GET /api/me/verification` | 7.3, 7.8 |
| `/account/personal` | `GET`/`PATCH /api/me` | 7.3, 7.8 |
| `/account/verification` | `/api/me/verification*` | 7.4, 7.8 |
| `/account/transfers` | `GET /api/wallet/movements`, `…/statement.csv` | 7.6, 7.8 |
| `/account/game-history` | `GET /api/me/game-rounds` | 10.7, 10.8 |
| `/account/safer-gambling` | `/api/me/safer-gambling*` | 7.5, 7.8 |
| `/account/security` | `GET /api/me/sessions` | 7.7, 7.8 |
| `/account/notifications` | `/api/me/notifications`, `…/notification-preferences` | 7.7, 7.8 |
| `/owner/overview` | `GET /api/office/overview` | 5.7, 5.9 |
| `/owner/add-funds` | `POST /api/office/reserve/additions` | 5.2, 5.9 |
| `/owner/send`, `/super-admin/send` | `GET /api/office/send-context`, transfers, take-back, funds-requests | 5.3, 5.9 |
| `/owner/network` | `GET /api/office/network` | 5.5, 5.9 |
| `/owner/accounts` | `/api/office/accounts*`, `/api/office/password-reset-requests` | 4.10, 5.5, 5.9 |
| `/owner/rtp` | `GET`/`PUT /api/office/rtp` | 5.8, 10.6 |
| `/owner/ledger`, `/super-admin/ledger` | `GET /api/office/ledger`, `.csv` | 5.6, 5.9 |
| `/owner/settings`, `/owner/settings/password` | `GET`/`PUT /api/office/settings`, `POST /api/office/me/password` | 5.8, 5.9 |
| `/super-admin/overview` | `GET /api/office/overview`, `POST /api/office/funds-requests` | 5.3, 5.7 |
| `/super-admin/admins`, `/admins/new` | `GET /api/office/accounts?role=admin`, `POST /api/office/admins`, pause/resume | 5.4, 5.5 |
| `/super-admin/transfers`, `/gaming`, `/gaming/:game` | `GET /api/office/reports/*` | 5.7, 5.9 |
| `/admin/counter`, `/counter/cash-out`, `/counter/code` | `/api/office/counter*` | 6.2–6.5, 6.7 |
| `/admin/create-player`, `/admin/players` | `POST`/`GET /api/office/players` | 5.4, 6.6, 6.7 |
| `/admin/transfers`, `/admin/games` | `GET /api/office/reports/*` | 6.6, 6.7 |
| **New screens** (not designed): owner creates super admin · staff TOTP enrolment · device-takeover SMS step · forced password change · sign-up counter picker + mobile OTP · proof-of-address review · password-reset queue (if O6 = manual) | as listed | 4.12, 5.9, 7.8 |

## Brief rules that are easy to drop (checked in self-review)

Kick-first-device switch with SMS code (4.8) · optional force-change on reset + device sign-out + `PW-` entry (4.10) · players can't change their own password (4.10) · a cash-out code request counts as a withdrawal for cashback (8.2) · skipped-cashback "Not paid" row (8.3) · per-player daily cash-out limit (6.4, 6.5) · verification deadline gates withdrawals (7.4, 6.4, 6.5, 9.4) · every movement visible to all levels above + per-level reconciliation (3.3, 3.6, 5.6) · no deposit limits and no session timer (nothing builds them) · the same live-state dots everywhere (11.4 status enum).

## Execution notes

- Fake providers come first in each provider milestone; real adapters plug in when O3–O5 are decided and must pass the same contract suite.
- Windows development: integration tests need Docker Desktop running (testcontainers).
- Before starting a task, read its Interfaces block and the spec section it cites. Where a task says **Verify at setup**, record the finding in the PR description, and update the spec if it changes a decision.
