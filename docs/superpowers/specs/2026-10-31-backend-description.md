# [BRAND] Backend — System Description

**Date:** 2026-10-31 · **Status:** draft for the user's review · **Implements:** the product in `Screens.md` (the design brief) and the frontend in `frontend/`
**Plan:** `docs/superpowers/plans/2026-10-31-backend/00-index.md`

Every statement below carries one of three marks:

- **Decided** — the user chose it (date given). Change only with the user.
- **Recommended (confirm)** — added by this document because a requirement needs it; the user has not picked it yet. Each says which requirement it serves.
- **Open** — must be answered before the task that depends on it starts (list in §15).

Placeholders from the brief stay as written: `[BRAND]`, `[DOMAIN]`, `[X]%`, `[TIME]`, `[N] hours`, `[AMOUNT]`, `[Provider]`, `[LICENCE NUMBER & REGULATOR]`, `[CASHBACK TERMS]`, … No vendor of odds, games, payments or SMS is named anywhere; each is an adapter behind an interface until chosen.

---

## 1. Purpose and scope

[BRAND] is a sports-betting and casino product for Tunisia, sold through a network of shop counters and online. The backend is the system of record for money, accounts and bets. It serves the existing React frontend (EN/FR/AR, responsive web) and the back office for four roles.

In scope: accounts and the role tree, sign-in and devices, the money ledger, back-office funds, the counter, cash-out codes, player accounts and verification, safer gambling, daily cashback, online payments, casino / live casino through a game aggregator (virtuals dropped 2026-11-23), sports and in-play through an odds feed, promotions, reports, the edge (Cloudflare) and the infrastructure.

Out of scope: native apps (Decided: responsive web), the legal text of Terms/Privacy (Open: supplied by the operator), the providers' own systems.

**Launch:** everything at once (Decided 2026-10-31). Internally the work is staged (plan milestones), and staging runs continuously from the first weeks.

## 2. What this document overrides in `Screens.md`

`Screens.md` §04 predates these decisions. Where they disagree, **this table wins**.

| Topic | `Screens.md` says | Now (Decided) | Date |
| --- | --- | --- | --- |
| National ID (CIN) | Collected at sign-up, verification step "CIN front and back", shown at counter | **No CIN anywhere.** Not collected, stored, shown or checked | 2026-10-30 |
| Counter ID check | "Staff tick an ID check before Pay out unlocks" | **No ID check.** Counter cash-outs are paid in one step, **with no SMS code** (2026-11-28; was an SMS code); code pay-outs use the player's own cash-out code | 2026-10-30, 2026-11-28 |
| Verification | Four steps incl. CIN | **Three steps:** mobile (SMS), personal details, proof of address | 2026-10-30 |
| "Until verified, every cash-out needs the CIN shown" | — | Removed. Verification never blocks a withdrawal; the verification deadline is gone (§5.8) | 2026-10-30, 2026-11-28 |
| Password reset request | Mobile + last 4 digits of CIN | **Mobile only.** The new password is sent by SMS to the account's mobile; receiving it is the proof | 2026-10-30 |
| Amount precision | "Player amounts use 2 decimals (1,250.00 TND)" | **3 decimals (millimes): 1,250.000 TND.** Back-office totals stay whole dinars. Odds and RTP stay 2 decimals | 2026-10-30 |
| Name/DOB/CIN lock | "lock once checked" | Name and date of birth lock once checked | 2026-10-30 |
| Admin "creates players after an in-person ID check" (§03) | — | Admins create players **without** an ID check | 2026-10-30 |

Everything else in `Screens.md` §03–§04 stands (roles, money flow, references, sign-in, cashback, counters, removed-on-purpose list, live states).

## 3. Decisions log

| # | Decision | Mark | Date |
| --- | --- | --- | --- |
| D1 | Languages EN / FR / AR, Arabic right-to-left | Decided | 2026-10-20 |
| D2 | Responsive web, not native | Decided | 2026-10-20 |
| D3 | Backend: **Go + PostgreSQL** | Decided | 2026-10-30 |
| D4 | Hosting in the EU is fine when data is encrypted | Decided | 2026-10-30 |
| D5 | No CIN anywhere; no ID check at the counter | Decided | 2026-10-30 |
| D6 | Counter cash-out confirmed by SMS code to the player — **reversed 2026-11-28**: paid in one step, no SMS code, and no verification block on any withdrawal (spec 2026-11-28 §1a) | Decided | 2026-10-30, 2026-11-28 |
| D7 | Password reset by mobile only (new password by SMS) | Decided | 2026-10-30 |
| D8 | Amounts in millimes (3 decimals); typed amounts read by the app's language | Decided | 2026-10-30 |
| D9 | Odds, live scores, results: **bought data feed**, automatic settlement | Decided | 2026-10-31 |
| D10 | Casino, live casino, virtuals: **game aggregator** (seamless wallet) | Decided | 2026-10-31 |
| D11 | Online sign-up: **player picks a counter** (governorate → counter list) | Decided | 2026-10-31 |
| D12 | **One launch** with every feature | Decided | 2026-10-31 |
| D13 | Cloudflare in front of everything | Decided (the user asked for Cloudflare security) | 2026-10-31 |
| D14 | Casino demo for **signed-in players only**, on **100 TND of play money per player and Tunis day** (casino extras piece 2, 2026-11-28; it replaced 2026-11-25's 3 minutes per game) | Decided | 2026-11-28 |
| R1 | Three hostnames: `[DOMAIN]` players, `office.[DOMAIN]` staff behind Cloudflare Access, `hooks.[DOMAIN]` providers | **Decided** — "hard to breach": staff and provider traffic get their own gate | 2026-10-31 |
| R2 | Cloudflare **Business** plan | **Decided** — NAT-aware rate limiting (see §10.2) | 2026-10-31 |
| R3 | **OVHcloud (France)**: VMs + managed PostgreSQL with point-in-time recovery + private network (verify the exact database offer before buying) | **Decided** — "easy to maintain", RPO target | 2026-10-31 |
| R4 | No message broker, no Redis at launch: PostgreSQL `LISTEN/NOTIFY` carries price and cache-invalidation events | Recommended (confirm) — fewest moving parts; upgrade path in §6.4 | |
| R5 | Session lifetimes: player 30 days with "remember me", otherwise until the browser closes (server cap 12 h); staff 12 h absolute | Recommended (confirm) — the brief sets none | |

## 4. Actors, the account tree and permissions

```
Owner (1)
└── Super admin (region, e.g. "SA-01 · Tunis North")
    └── Admin = shop counter (e.g. "0142 · Ariana Soghra")
        └── Player
```

- Each level creates the level directly below it (Decided, brief §03). Online sign-ups create a player under the counter the player picks (D11). The owner creating a super admin has no design yet (frontend task in the plan).
- The owner and super admins send money to anyone below them (2026-11-28: the owner to super admins, admins and players; a super admin to its admins and players; a player gets it in cash, as a transfer TX-, never a counter top-up). Each level takes money back only from the level directly below, and can ask the level above for funds (requests show on the sender's Send screen).
- Every movement appears in the ledger of every level above it, and each level's balance reconciles with the transfers in and out of it (brief §03).

**Permission rule (all endpoints):** a staff member acts only on their own account and accounts in their subtree; out-of-subtree resources answer `404 NOT_FOUND` (never `403`, so IDs can't be probed). Players act only on themselves. Enforced in Go queries (every query takes the actor's account ID) and proven by an authorization test matrix (plan 13). No database row-level security (see §9).

| Capability | Owner | Super admin | Admin (counter) | Player |
| --- | --- | --- | --- | --- |
| Add new TND to the reserve (TOTP code) | ✓ | | | |
| Send / take back / answer requests | to SAs | to own admins | — | — |
| Ask the level above for funds | — | ✓ | ✓ | — |
| Create account below | SA (new screen) | Admin + opening funds | Player + first top-up | — |
| Reset any password, sign a device out | ✓ (any) | own subtree (Recommended (confirm)) | — | — |
| Pause / resume accounts below | ✓ | own admins | — | — |
| Ledger, transfer and gaming reports | whole network | own region | own counter | own history |
| Settings (cashback, sign-in, counters, RTP) | ✓ | | | |
| Counter: top up, cash out (one step), pay codes | | | ✓ own players | |
| Bet, play, deposit, withdraw, cash-out code | | | | ✓ |
| Review proof of address | Open (§15 O7) | | | |

## 5. Business rules

### 5.1 Currency and amounts (Decided)

- TND only. No coins, no conversion.
- Stored and computed as **integer millimes** (`int64`; 1 TND = 1000 millimes). No floating point in any money path.
- Players see 3 decimals (`1,250.000 TND`); back-office totals show whole dinars. Display is the frontend's job.
- Payouts round **down** to the millime. Percentages (cashback, margins) are basis points (`int`, 1 % = 100 bp) and round down.
- Odds are kept at **2 decimals**, stored as integer hundredths (`145` = 1.45). Feed prices with more precision are **rounded down** at ingest (Recommended (confirm): standard practice, never pays more than displayed).

### 5.2 References (Decided list; meanings are this document's inference — confirm)

Every movement carries a reference: prefix + number from a per-prefix sequence.

| Prefix | Inferred meaning |
| --- | --- |
| TX- | Transfer between back-office levels (send, take back, request fill, reserve addition, opening funds) |
| TP- | Counter top-up (cash in) |
| DP- | Online deposit |
| WD- | Withdrawal: online, or counter cash-out |
| CC- | Cash-out code (request, hold, collection, cancel, expiry) |
| CB- | Daily cashback (paid or "not paid" row) |
| RQ- | Funds request to the level above |
| PW- | Password reset (request or staff reset) |
| SI- | Sign-in event (device, IP, result) |
| BT- | Sports bet (used by the frontend) |

Game rounds keep the aggregator's round ID.

### 5.3 Ledger and reconciliation (Decided intent, Recommended mechanism)

- **Double entry.** Every money movement is one ledger transaction with two or more entries whose amounts sum to zero. Wallets hold the running balance; every entry stores `balance_after`.
- **Wallets.** Owner: `reserve`. Super admin and admin: `balance` (an admin's is the counter float). Player: `cash` (withdrawable), `bonus`, `hold` (cash-out codes and pending online withdrawals), `debt` (≤ 0, see §5.12). System: `mint` (source of new TND), `house` (stakes and wins), `gateway` (online payments in transit), `aggregator` (game money), `promotions`.
- **Floors.** Player `cash`, `bonus`, `hold` and all back-office balances can't go below 0 (database `CHECK` + posting code). System wallets have no floor.
- **Append-only.** The application's database role may `INSERT` and `SELECT` ledger tables, never `UPDATE` or `DELETE` (database grants). Corrections are new transactions.
- **Visibility.** At posting time, one scope row is written per ancestor of every touched account, so "every level above sees it" is one indexed lookup.
- **Reconciliation** (daily job and on demand): each wallet's balance = sum of its entries; each transaction sums to zero; per wallet and Tunis business day, opening + in − out = closing. A mismatch raises a paging alert; a human investigates.

### 5.4 Sign-in, devices and IPs (Decided, brief §04)

- Every role signs in with mobile + password. Login body: `{ mobile, password, remember }` (existing frontend contract).
- **One device per account.** A second device is refused with `409 DEVICE_IN_USE` and the existing `details` shape `{ activeDevice: {kind,label,ip,place,since}, thisDevice: {kind,label,ip,refusedAt} }`.
- **One IP per device.** If a session's IP changes, the session ends; the next request answers `401 UNAUTHENTICATED` with `details.reason = "IP_CHANGED"` so the frontend can explain it.
- **Owner switch:** "sign the first device out" — the newest sign-in wins after an SMS code to the account's mobile. Default: sign the first device out (user, 2026-11-26; was refuse); the owner can set refuse in Settings.
- Device identity: a random device token in a long-lived `__Host-` cookie, plus a label from the user agent. Client IP: `CF-Connecting-IP` only (§10.4).
- Staff (owner, super admin, admin) add a **TOTP** second factor at sign-in (Recommended (confirm): money-moving roles; the owner settings already show "2-step verification").
- Paused or closed accounts can't sign in. Self-excluded or on-break players **can** sign in to see balances and withdraw, but can't bet, play or deposit (Recommended (confirm): their money must stay reachable).

### 5.5 Passwords (Decided)

- Stored as Argon2id hashes with a server-side pepper; nobody, the owner included, can read one.
- The owner can set or reset any account's password (generated or typed), optionally forcing the user to choose their own at next sign-in. A reset signs the current device out and is logged (`PW-`).
- Players can't change their own password, except when a staff reset forced "choose at next sign-in".
- **Reset request:** mobile only, Turnstile-protected, answers `202 { reference, createdAt, maskedMobile }` whether or not the mobile exists (no account discovery). Processing: Open (§15 O6) — automatic (generate a readable password, SMS it, end sessions) or the account-team queue described in the current UI copy ("usually within 15 minutes").

### 5.6 Counters (Decided)

- Each counter tracks, per Tunis business day: cash **taken** (top-ups), **paid** (cash-outs and codes) and **in drawer** (taken − paid).
- **Top-up:** counter float → player cash (`TP-`); drawer taken increases.
- **Cash-out at the counter:** staff pick the player and enter the amount → **Pay out**: player cash → counter float (`WD-`, channel counter); drawer paid increases (2026-11-28: no SMS code any more; a cashier can pay out a player who isn't there, so the audit log and the drawer are the controls). `counter_cashout_challenges` keeps the code-era rows as history and is no longer written.
- **Per-player daily cash-out limit** `[AMOUNT]` TND (owner setting) covers counter cash-outs and codes.
- A cash-out can't exceed the player's cash, the drawer's cash, or the remaining daily limit.

### 5.7 Cash-out codes (Decided)

- The player requests a code for a fixed amount; the amount moves cash → hold. 6 digits, valid `[N] hours`, collectable only at the player's own counter. One active code at a time (the frontend shows one).
- The code is sent by SMS and shown once in the app; stored only as an HMAC.
- Collection: staff type the code → the counter sees amount, player and reference → Pay out moves hold → counter float (`CC-`); drawer paid increases.
- Cancel or expiry moves hold → cash.
- **Brute-force guard:** 5 failed code checks per staff session in 10 minutes lock code checks for that session for 15 minutes and alert the owner (Recommended (confirm)).
- Requesting a code counts as a withdrawal for cashback (§5.9). Whether cancelling brings that day's cashback back: Open (O8).

### 5.8 Verification (Decided: three steps)

1. Mobile — confirmed by SMS during sign-up.
2. Personal details — name, date of birth (18+), governorate, address.
3. Proof of address — an image or PDF upload, reviewed by a person (reviewer role: Open O7).

- Name and date of birth lock once checked; corrections go through the counter.
- Verification never blocks a withdrawal (2026-11-28; O9 closed): there is no deadline any more, online, by code or at the counter.

### 5.9 Daily cashback (Decided, brief §04)

- `[X]%` of the previous Tunis calendar day's **net losses** (stakes − wins) across the products enabled in settings (sports, casino, live casino), paid as cash at `[TIME]` (Africa/Tunis).
- **Not paid** if the player withdrew in the 24 hours before the payout time. Withdrawal = online withdrawal request, cash-out code request, counter cash-out. A skipped day shows in transfer history as "Not paid · withdrawal within 24h", 0.000 TND.
- Days with no net loss produce no row.
- Settings: rate (bp), payout time, basis, products. Counting basis: entries by the time they hit the ledger (stake at placement, win at settlement); Open O10 if the operator wants settlement-day basis for sports.
- The job is idempotent per (player, day); a rerun never pays twice.

### 5.10 Safer gambling (Decided list, brief §04)

- Loss limit (day / week / month): lowering applies now; raising applies after 24 h (Recommended (confirm), the usual cooling-off).
- Reality-check reminder at an interval the player sets (Open O11: whether this counts as the removed session timer).
- Take a break: 24 h / 7 d / 30 d. Self-exclusion: 6 months or more, irreversible until it ends.
- Enforced on the server at bet placement, casino debit, deposit and promotion opt-in.
- **Removed on purpose** (Decided): no deposit limits, no session timer.

### 5.11 Promotions and bonus (partly Open)

- Welcome offer chosen at sign-up (sports, casino or none), promotion opt-in, bonus code on deposit.
- Bonus money sits in the `bonus` wallet; stakes use cash first, then bonus (the frontend's rule).
- Wagering requirements, conversion of bonus wins, expiry: Open O12 (`[CASHBACK TERMS]`, offer terms).

### 5.12 Sports betting (Decided: data feed, automatic settlement)

- Singles and multiples; one pick per event in a multiple (the frontend rule).
- **Price check:** the bet carries the price version the player saw; if the price moved, the bet is refused with `409 PRICE_CHANGED` and the new prices, unless the player accepts better odds (Recommended (confirm) default: accept higher, refuse lower).
- **In-play delay:** live bets wait `liveDelaySeconds` (owner setting; Recommended 5 s) and are re-checked for suspension and price before acceptance.
- Max stake and max payout per bet: owner settings (`[AMOUNT]`).
- Potential return = ⌊stake × Π odds⌋ in millimes, capped at max payout.
- **Settlement** from feed results: won, lost, void (void legs count as odds 1.00). Wins credit cash through the debt-first rule below.
- **Result corrections (resettlement):** the difference is posted. If a reversal is larger than the player's cash (they already withdrew), cash goes to 0 and the rest is booked to `debt`. While debt < 0, withdrawals are refused (`DEBT_OUTSTANDING`). Every later credit (win, top-up, deposit, cashback) repays debt first. Cash never goes negative.
- **Early cash-out:** value = ⌊stake × Π placed odds ÷ Π current odds × (1 − margin)⌋, offered only while every leg's market is open; void legs count as 1.00 on both sides. Margin: owner setting (Open O13). The client sends the value it saw; the server recomputes and refuses with `PRICE_CHANGED` if it moved.
- Live states: live now / finished / not started, the same everywhere (brief).

### 5.13 Casino, live casino and virtuals (Decided: aggregator, seamless wallet)

- Games run on the aggregator; the backend holds the money. The aggregator calls our wallet API to authenticate, read the balance, debit (bet), credit (win) and roll back.
- Every provider transaction ID is applied exactly once. A rollback that arrives before its debit is recorded so the late debit is refused.
- Debits use cash then bonus, and are refused when the player is on a break, excluded, past the loss limit or out of money.
- Demo mode, for signed-in players only (D14), plays on **play money**: 100 TND (`casino.DemoDaily`) per player and Tunis day, one balance across every game. A demo launch is a normal single-use launch token marked `game_launches.demo`; the aggregator gets a real-mode launch, and the wallet sends every call on that token to the demo handlers (`internal/casino/wallet/demo.go`): balance, debit (refused `INSUFFICIENT_FUNDS` past the play money), credit and rollback move only `demo_wallets` (player + day, made at 100 TND when the day's balance first moves; wins can take it above 100 TND) and store each transaction ID once in `demo_wallet_txns` (same replay, tombstone and settled-round rules as `casino_wallet_txns`). A demo call never posts to the ledger, opens a game round, writes `casino_wallet_txns`, or asks safer gambling, promotions or cashback; a break, self-exclusion or loss limit doesn't stop it. The day is the call's Tunis day (a round crossing midnight settles into the new day). The launch answers `demoBalanceMillimes`; `GET /api/me/demo-balance` gives today's play money (the game page reads it every 5 s). Needs the aggregator's written OK before launch (O4): it bills real-mode rounds as real play.
- **RTP control** (owner page): the owner picks among each game's certified RTP variants offered by the aggregator; the backend stores the choice and pushes it where the aggregator's API allows. Guardrails (floor/ceiling) are validated server-side. Support for this is a provider-selection criterion.
- **Virtuals:** dropped (user, 2026-11-23, Session 22): no virtuals page, game kind or cashback product; O14 is closed.
- **Weekly jackpot** (casino extras piece 3, 2026-11-29; migration 0016 `jackpot_drops`): the owner saves a week (`POST /api/office/jackpot`, a total and the Minor share; one week ahead at most); saving draws each tier's drop moment within its 7 days with `crypto/rand`, never answered or logged. In `debit`, after a real stake is posted (never a demo one), the earliest due unwon tier is claimed (`FOR UPDATE SKIP LOCKED`, one tier per stake) and paid house → the player (debt first, then cash), kind `jackpot_win`, GR-, meta.product `jackpot`; with an in-app notification (`jackpot_won`) and the live `notification` event that opens the player's celebration. An unwon tier stays due past its week. The daily report counts the prize in wins; cashback and the loss limit don't. The lobby banner reads `GET /api/casino/jackpot`.
- **Most played and returns by player** (piece 4): `GET /api/games/top` (settled real-money rounds of 30 days, with each game's biggest win); `GET /api/office/rtp/players` and `/{id}` (owner; a player's real return, flagged outside `rtp.playerMinBP`/`playerMaxBP` once 50 TND was staked; flags set by `PUT /api/office/rtp/player-flags`).
- **Reports by product and game** (piece 6; migration 0017 `report_daily_games`): the hourly report job also sums play per player, day, product (sports, casino, liveCasino, jackpot) and game; the gaming report adds `products`, `games` and a dense `series`, and `GET /api/office/reports/games/{game}` answers one game's totals, days and accounts below.
- Provider-selection criteria include TND with 3-decimal minor units.

### 5.14 Online payments (Decided: hosted payment page; provider Open)

- Deposit methods on screen: bank card, e-wallet, mobile payment, bank transfer, voucher; the player finishes on the provider's secure page (`[Payment provider]`).
- Deposits are credited only from a verified provider webhook (`DP-`), never from the browser redirect.
- Online withdrawals (card, mobile payment, bank) move cash → hold, then a provider payout or an owner-processed queue (Open O15); success settles the hold, failure releases it (`WD-`).
- No deposit limits (Decided). Per-deposit `[MIN]–[MAX]` are the provider's.

### 5.15 Notifications and SMS

- SMS only to Tunisian mobiles (+216, 8 digits). Templates in EN, FR and AR in the player's language.
- Sent from a transactional outbox (written in the same database transaction as the business change), with retries.
- Caps per mobile and per IP per day (owner settings) against SMS-pumping fraud.
- In-app notifications list and preferences (account Notifications page).

### 5.16 Settings (owner)

Typed and versioned, with history and audit: cashback (rate bp, time, basis, products) · sign-in (one device, one IP, second device: refuse | sign first out) · counters (daily cash-out limit, code validity hours) · betting (max stake, max payout, live delay, cash-out margin) · SMS caps · RTP guardrails · password-reset mode. Any setting still holding a placeholder makes the production readiness check fail.

### 5.17 Audit

Every staff action (create, send, take back, reset, sign out, pause, settings change, verification review, code check) writes an audit row: actor, action, target, before/after, IP, time. Visible to staff through the ledger (`PW-`, `SI-`) and an owner audit view.

## 6. Architecture

### 6.1 Overview

```
 Players ──┐                ┌─ [DOMAIN]          SPA (Workers Static Assets) + /api → origin
 Staff ────┼─► Cloudflare ──┼─ office.[DOMAIN]   Access-gated SPA + /api → origin
 Providers ┘  WAF · rate    └─ hooks.[DOMAIN]    IP-allowlisted provider callbacks → origin
              limits · Turnstile · bots
                      │  Cloudflare Tunnel (outbound-only, 2 cloudflared replicas)
                      ▼
          ┌──────────── EU private network ─────────────┐
          │ api ×2      (Go, HTTP + SSE)                │
          │ worker ×2   (Go: feed, settlement, cashback, │
          │              outbox, expiry, reports)       │
          │ PostgreSQL  (managed: primary + standby,    │
          │              PITR, private only)            │
          └─────────────────────────────────────────────┘
          R2 (EU jurisdiction): uploads, backups
```

- **One Go binary, two roles** (`soussabet api`, `soussabet worker`): a modular monolith — one codebase, one deploy, separate processes so feed ingestion or a job can't slow the API.
- Jobs that must run once (feed ingestion, settlement, cashback, expiry, reports) take a PostgreSQL advisory lock; the second worker is a hot standby.
- The API is stateless: sessions, rate limits and idempotency live in PostgreSQL. Any API instance can serve any request.

### 6.2 Hostnames and routing (R1, Recommended (confirm))

| Host | Serves | Gate |
| --- | --- | --- |
| `[DOMAIN]` | Player SPA from Workers Static Assets; `/api/*` to the Tunnel origin | WAF, rate limits, Turnstile on auth forms |
| `office.[DOMAIN]` | Same SPA build; `/api/*` incl. `/api/office/*` to the origin | **Cloudflare Access** (staff identity) + app session + TOTP. The API also validates `Cf-Access-Jwt-Assertion` against `https://<team>.cloudflareaccess.com/cdn-cgi/access/certs` (`aud` = the app's AUD tag, `iss` = the team domain) |
| `hooks.[DOMAIN]` | `/hooks/*` provider callbacks | WAF custom rule: provider IP allowlist; app: HMAC signature + timestamp |

The Go server routes by `Host`: `/api/office/*` exists only on the office host, `/hooks/*` only on the hooks host. A route on the wrong host answers 404.

### 6.3 Request path (player bet)

Browser → Cloudflare (WAF, rate limit) → Tunnel → `api` → session check (cookie → token hash → session row, device + IP match) → idempotency check → safer-gambling check → price check against the in-memory price cache → (live: wait the delay, re-check) → one database transaction: lock wallets, post the stake, insert the bet, store the idempotent response → 201 → SSE pushes balance and bet updates.

### 6.4 Live prices without a broker (R4)

- The worker holds the feed's price book in memory, writes a snapshot table every second (batch upsert), and sends compact `NOTIFY prices` messages (chunked under PostgreSQL's 8000-byte payload limit).
- Each API instance loads the snapshot at start, then `LISTEN`s on a dedicated connection and keeps its own in-memory cache. SSE fans out to subscribed browsers.
- **Upgrade trigger:** if the load test (plan 13) shows NOTIFY throughput or price latency missing the SLO (§11.4), move the price bus to NATS. The `prices.Bus` interface exists for that swap.

### 6.5 Module layout (Go)

`internal/` packages, each owning its tables and endpoints: `config, httpx, db, money, ids, crypto, settings, audit, ratelimit, notify, otp, auth, accounts, ledger, idem, office, counter, cashout, player, safer, cashback, payments, casino, sports, promos, realtime, reports, jobs, storage`. Interfaces are defined where they're used (Go convention); providers sit behind `payments.Gateway`, `casino.Aggregator`, `sports.Feed`, `notify.Sender`.

## 7. Technology (versions pinned in plan Task 1.1)

| Area | Choice | Why |
| --- | --- | --- |
| Language | Go (current stable; floor 1.26) | D3; static binary, fast, simple |
| HTTP | `net/http` (method + path patterns), no framework | Fewer dependencies |
| Contract | OpenAPI 3.1 file `backend/api/openapi.yaml` (source of truth); Go server types by `oapi-codegen` v2 (strict server, standard-library mode — verify at setup); frontend Zod schemas generated from the same file (generator chosen at Task 1.4 after verifying Zod 4 output) | One contract, no drift |
| Database | PostgreSQL (floor 17) with `pgx/v5` + `pgxpool`; queries in SQL files compiled by `sqlc` (type-checked against the schema at build) | Go database skill: no ORM, explicit SQL |
| Migrations | `golang-migrate` (versioned SQL, expand/contract) | Go database skill |
| Crypto | stdlib AES-256-GCM, HMAC-SHA-256; `golang.org/x/crypto/argon2`; `pquerna/otp` (TOTP); `coreos/go-oidc/v3` (Access JWT, Cloudflare's Go example) | Standard libraries |
| Storage | Cloudflare R2 via `aws-sdk-go-v2` (S3 API, presigned URLs) | EU jurisdiction bucket |
| Observability | `log/slog` JSON; OpenTelemetry traces and metrics via OTLP | Vendor-neutral |
| Tests | `testing`, `testcontainers-go` (real PostgreSQL), `pgregory.net/rapid` (property tests), k6 (load), Playwright (frontend e2e), OWASP ZAP (baseline) | Real database in tests |
| Lint/security | `golangci-lint` (errcheck, staticcheck, govet, gosec, forbidigo: no `float64` in money packages), `govulncheck`, `gitleaks` | "Fewer bugs" |
| Container | multi-stage build, distroless static non-root base (tag pinned at setup), timezone data embedded (`time/tzdata`) | Small attack surface |
| Infra as code | Terraform (Cloudflare provider) for zone, WAF, rules, Tunnel, Access, R2; Ansible for VMs; Cloudflare CLI `cf` for the Workers Static Assets deploy (per the Cloudflare skill) | Reproducible |
| Secrets | `sops` + `age`; decrypted at deploy to a tmpfs file | No secrets in the repo |

## 8. API

### 8.1 Conventions

- Base path `/api` on the player and office hosts (same-origin; the existing `apiRequest` stays). Office-only routes under `/api/office/*`. Provider callbacks under `/hooks/*` on the hooks host.
- JSON only. Request bodies capped at 1 MB (uploads go straight to R2).
- **Money** fields are integers in millimes, named `…Millimes` (e.g. `balanceMillimes`). The frontend converts in one place: `frontend/src/shared/api/money.ts` (`fromMillimes`, `toMillimes`). **Odds** are strings with 2 decimals (`"1.45"`) plus an integer `priceVersion`.
- **Time:** RFC 3339 with offset, UTC. Business days and report periods use Africa/Tunis.
- **IDs:** public string IDs (`P-104233`, `SA-01`, `0142`, references like `TX-90412`). Internal integer keys never leave the server.
- **Pagination:** cursor (`?cursor=…&limit=…`, max 200), newest first.
- **Idempotency:** every request that moves money sends `Idempotency-Key: <uuid>`. Same key + same body replays the stored response. Same key + different body → `422 IDEMPOTENCY_MISMATCH`. Same key while the first is still running → `409 IN_PROGRESS`.
- **CSRF:** cookies are `SameSite=Strict`; non-GET requests must also have `Content-Type: application/json` and a same-site `Origin` / `Sec-Fetch-Site`.
- **Cookies:** `__Host-sb_sess` (session) and `__Host-sb_dev` (device): `HttpOnly; Secure; SameSite=Strict; Path=/`.
- **Rate limits:** `429 RATE_LIMITED` with `Retry-After`.

### 8.2 Error codes (body `{ code, message, details }`, existing frontend contract)

| Code | HTTP | Notes |
| --- | --- | --- |
| UNAUTHENTICATED | 401 | `details.reason`: `NO_SESSION`, `EXPIRED`, `IP_CHANGED`, `DEVICE_CHANGED`, `SIGNED_OUT_ELSEWHERE` |
| INVALID_CREDENTIALS | 401 | Same answer for unknown mobile and wrong password |
| TOTP_REQUIRED | 401 | Staff continue with `POST /api/auth/totp` |
| MUST_CHANGE_PASSWORD | 403 | Continue with `POST /api/auth/password` |
| DEVICE_IN_USE | 409 | `details` = device-conflict shape (+ `takeoverChallengeId` when the owner switch is "sign first out") |
| TURNSTILE_FAILED | 403 | |
| FORBIDDEN | 403 | Role not allowed for this action |
| NOT_FOUND | 404 | Includes out-of-subtree resources |
| VALIDATION | 400 | `details.fields: { name: errorKey }` |
| IDEMPOTENCY_KEY_REQUIRED | 400 | |
| IDEMPOTENCY_MISMATCH | 422 | |
| IN_PROGRESS | 409 | |
| INSUFFICIENT_FUNDS | 409 | `details.wallet` |
| LIMIT_REACHED | 409 | `details.limit`: `DAILY_CASHOUT`, `LOSS_LIMIT`, `MAX_STAKE`, `MAX_PAYOUT`, `DRAWER`, `SMS_CAP` |
| DEBT_OUTSTANDING | 409 | `details.debtMillimes` |
| ON_BREAK / SELF_EXCLUDED | 403 | `details.until` |
| PRICE_CHANGED | 409 | `details.prices` (new prices and versions) or `details.cashOutMillimes` |
| MARKET_SUSPENDED | 409 | |
| CODE_INVALID | 400 | `details.attemptsLeft` |
| CODE_EXPIRED | 410 | |
| CODE_LOCKED | 423 | `details.until` |
| RATE_LIMITED | 429 | |
| PROVIDER_UNAVAILABLE | 503 | Feed, aggregator, payment or SMS down |
| INTERNAL | 500 | Never includes internals |

### 8.3 Endpoint catalog

The screen-by-screen coverage table (every route in `frontend/src/app/router.tsx` → endpoints → plan task) is in the plan index.

- **Session & auth:** `GET /api/session` · `POST /api/auth/login` `{mobile,password,remember,turnstileToken}` → Session · `POST /api/auth/totp` · `POST /api/auth/password` (forced change) · `POST /api/auth/device-takeover` `{challengeId, code}` · `POST /api/auth/logout` → 204 · `POST /api/auth/password-reset-requests` `{mobile,turnstileToken}` → 202 `{reference,createdAt,maskedMobile}`.
- **Sign-up:** `GET /api/counters?governorate=` · `POST /api/signup/mobile-challenges` · `POST /api/signup/mobile-challenges/{id}/verify` · `POST /api/signup`.
- **Player account:** `GET|PATCH /api/me` · `GET /api/me/verification` · `POST /api/me/verification/proof-of-address/upload-url` · `POST /api/me/verification/proof-of-address` · `GET /api/me/sessions` · `GET|PUT /api/me/safer-gambling` (+ `POST …/break`, `POST …/self-exclusion`) · `GET /api/me/notifications` · `PUT /api/me/notification-preferences` · `PUT|DELETE /api/me/favourites/{slug}` · `GET /api/me/game-rounds`.
- **Wallet:** `GET /api/wallet` · `GET /api/wallet/movements` (kinds: cashTopUp, deposit, cashOut, withdrawal, cashback, received — money sent from above, TX-) · `GET /api/wallet/statement.csv` · `GET /api/cashback/status` · `POST /api/deposits` · `GET /api/deposits/{ref}` · `POST /api/withdrawals` · `POST /api/cash-out-codes` · `GET /api/cash-out-codes/current` · `POST /api/cash-out-codes/{ref}/resend` · `DELETE /api/cash-out-codes/{ref}`.
- **Sports:** `GET /api/sports` · `GET /api/events` (sport, live, competition, letter) · `GET /api/events/{id}` · `POST /api/bets` · `GET /api/bets?status=` · `POST /api/bets/{ref}/cash-out`.
- **Casino:** `GET /api/games` · `GET /api/games/{slug}` · `POST /api/games/{slug}/launch` `{mode, language}` → `{url, demoBalanceMillimes?}` · `GET /api/me/demo-balance` → `{balanceMillimes}`.
- **Promotions:** `GET /api/promotions` · `POST /api/promotions/{id}/opt-in`.
- **Realtime:** `GET /api/stream` (SSE; topics: wallet, bets, events by ID, notifications; heartbeat every 20 s).
- **Office (owner / super admin):** `GET /api/office/overview` · `POST /api/office/reserve/additions` · `GET /api/office/send-context` · `GET /api/office/recipients` (search anyone below) · `POST /api/office/transfers` · `POST /api/office/transfers/take-back` · `POST /api/office/funds-requests` · `POST /api/office/funds-requests/{ref}/fill|decline` · `GET /api/office/network` · `GET /api/office/accounts` · `GET /api/office/accounts/{id}` · `POST /api/office/accounts/{id}/password` · `POST /api/office/accounts/{id}/sign-out` · `POST /api/office/accounts/{id}/pause|resume` · `POST /api/office/super-admins` · `POST /api/office/admins` · `GET /api/office/ledger` · `GET /api/office/ledger.csv` · `GET /api/office/reports/{transfers|gaming|games/{game}}` · `GET|PUT /api/office/settings` · `GET|PUT /api/office/rtp` · `POST /api/office/me/password` · `POST /api/office/me/totp/enroll|confirm` · `GET /api/office/password-reset-requests` · `GET /api/office/verifications` · `POST /api/office/verifications/{id}/approve|reject` · `GET /api/office/audit`.
- **Office (counter):** `GET /api/office/counter` · `GET /api/office/counter/players` · `POST /api/office/counter/top-ups` · `POST /api/office/counter/cash-outs` (one step) · `POST /api/office/counter/codes/check` · `POST /api/office/counter/codes/{ref}/pay` · `POST /api/office/players` · `GET /api/office/players` · `GET /api/office/reports/counter-games`.
- **Hooks:** `/hooks/casino/{provider}/*` (wallet protocol) · `/hooks/payments/{provider}` · `/hooks/sms/{provider}/delivery`. The odds feed connects outbound from the worker (`/hooks/feed/{provider}` only if the provider pushes).

## 9. Data model (outline — every migration gets a human schema review before merge)

The Go database skill this project follows says AI-drafted schemas need review by a person who knows the data volumes; every migration task in the plan has that gate. It also rules out hidden SQL behaviour — **no row-level security, triggers, views or stored procedures**; subtree scoping lives in Go queries and is proven by tests. Plain `CHECK`, `UNIQUE`, foreign keys and grants are used. (This replaces the row-level security mentioned in an earlier chat answer.)

| Area | Tables (key columns; ∪ = unique) |
| --- | --- |
| Accounts | `accounts` (id, public_id ∪, role, parent_id, ancestors bigint[], display_name, status, created_by, created_at) · `account_profiles` (account_id, governorate, address_enc, shop fields for counters, region for SAs) |
| Contacts (encrypted) | `contacts` (account_id, mobile_enc, mobile_bidx ∪, email_enc, dob_enc, key_id) |
| Players | `players` (account_id, counter_id, language, odds_format, marketing, welcome_offer, verified_at, details_locked_at) |
| Identity | `credentials` (account_id, password_hash, must_change, changed_at) · `totp` (account_id, secret_enc, confirmed_at) · `devices` (id, account_id, token_hash ∪, kind, label, first_seen, last_seen) · `sessions` (id, account_id, device_id, token_hash ∪, ip inet, remember, created_at, last_seen_at, expires_at, revoked_at, revoke_reason) · `sign_in_events` (ref SI-, account_id, device, ip, result, at) |
| Challenges & limits | `otp_challenges` (id, purpose, subject, code_hmac, binding jsonb, attempts, expires_at, used_at) · `rate_limit_buckets` (key, window_start, count) · `password_reset_requests` (ref PW-, mobile_bidx, account_id, status, created_at, handled_by) |
| Ledger | `wallets` (id, account_id, kind, balance, floor, CHECK) · `ledger_txns` (id, ref ∪, kind, initiator_id, meta jsonb, created_at) · `ledger_entries` (id, txn_id, wallet_id, amount, balance_after, created_at; monthly partitions) · `ledger_txn_scopes` (txn_id, ancestor_account_id, created_at) · `idempotency_keys` (actor_id + key ∪, request_hash, status, response jsonb, created_at) · `reconciliation_runs` |
| Back office | `funds_requests` (ref RQ-, from_id, to_id, amount, note, status) |
| Counter | `drawer_days` (counter_id + business_date ∪, taken, paid) · `cashout_codes` (ref CC-, player_id, counter_id, code_hmac, amount, status, expires_at, hold_txn_id) · `counter_cashout_challenges` |
| Player | `verification_documents` (id, player_id, object_key, status, reviewed_by, reason) · `safer_settings` (player_id, loss_limit, pending_increase, reality_check_min, break_until, excluded_until) · `notifications`, `notification_prefs`, `favourites` |
| Cashback | `cashback_runs` (business_date, status) · `cashback_results` (player_id + business_date ∪, net_loss, amount, status paid/skipped, txn_id) |
| Payments | `payments` (ref DP-/WD-, player_id, direction, method, provider, provider_ref ∪, amount, status) · `payment_events` (provider + event_id ∪, payload, verified, processed_at) |
| Casino | `games` (slug ∪, provider_game_id, kind, category, rtp_variants, enabled) · `game_launches` · `game_rounds` (provider + round_id ∪, player_id, game, stake, win, status) · `casino_wallet_txns` (provider + provider_txn_id ∪, type, amount, round_id, ledger_txn_id, tombstone) · `rtp_settings` · `demo_wallets` (player + day ∪, balance; 0015) · `demo_wallet_txns` (provider + provider_txn_id ∪, type, amount, round_id, balance_after, tombstone; 0015) · `game_launches.demo` (0015; 0014's `demo_play_time` dropped) |
| Sports | `sports`, `competitions`, `events` (provider_id ∪, start_time, status, score) · `markets` (event_id, type, specifiers, status) · `outcomes` (market_id, name, result) · `current_prices` (outcome_id, odds_centi, version) · `bets` (ref BT-, player_id, mode, stake, potential_return, status, settled_version) · `bet_legs` (bet_id, outcome_id, odds_centi, price_version, result) · `settlement_events` |
| Platform | `settings` (key, value jsonb, version) · `settings_history` · `audit_log` · `outbox` (id, topic, payload, attempts, next_attempt_at, sent_at) · `sms_messages` · `report_daily` (account_id, business_date, metric columns) |

Grants: the app role can't `UPDATE`/`DELETE` `ledger_txns`, `ledger_entries`, `ledger_txn_scopes`, `audit_log`, `sign_in_events`. A separate migration role owns the schema.

## 10. Security

### 10.1 Threats that matter most here

Account takeover (SMS and password-reset abuse, CGNAT IP churn), double-spend races, forged provider callbacks, counter fraud (code guessing, collusion), staff-account compromise (money minting), DDoS and extortion (common for betting sites), PII leaks, supply-chain compromise. Plan Task 2.1 writes the full STRIDE model.

### 10.2 Cloudflare edge (D13; plan R2 = Business)

Facts checked on developers.cloudflare.com on 2026-10-31:

- **Rate limiting rules per plan:** Free 1 rule (IP only, 10 s); Pro 2 (IP only, periods up to 1 min); **Business 5 (IP and IP with NAT support, periods up to 10 min, timeouts up to 1 day)**; Enterprise 100. Header, cookie and JA3/JA4 counting needs Enterprise Advanced Rate Limiting. Many Tunisian mobile users share IPs behind carrier NAT, so edge limits are generous volumetric backstops; per-mobile and per-account limits live in the app (§10.4).
- **API Shield:** the subscription is Enterprise; schema-validation limits are listed for all plans (Business: 10 schemas, 2 MiB), Block action only below Enterprise. Use it if the plan allows (verify at setup).
- **Cloudflare Tunnel:** outbound-only connections (port 7844), up to 25 replicas per tunnel, traffic to the nearest replica. The origin opens **no inbound ports**.
- **Access JWT:** header `Cf-Access-Jwt-Assertion`; keys at `https://<team>.cloudflareaccess.com/cdn-cgi/access/certs`; check `aud` and `iss`.
- **Workers Static Assets:** `not_found_handling: "single-page-application"`; `run_worker_first` can send `/api/*` to Worker code.

Verify at setup (not checked yet): WAF managed rules and Super Bot Fight Mode on the chosen plan; `_headers` support for security headers on Workers Static Assets (fallback: Response Header Transform Rules); routing `/api/*` to the Tunnel origin (Worker route exclusion, or `run_worker_first: ["/api/*"]` with a pass-through `fetch`); the R2 EU jurisdiction endpoint; Access seat pricing for the staff count; the proxy idle timeout that sets the SSE heartbeat.

Edge configuration (all in Terraform):

- TLS 1.2 minimum, TLS 1.3 on, HSTS (1 year, includeSubDomains), Always Use HTTPS.
- WAF managed rules (OWASP core) on. Custom rules: hooks host allows only provider IP lists; office host requires Access; only GET/HEAD on static paths. Geo restriction: Open O16.
- Rate-limit rules (Business, 5): auth paths per IP-with-NAT; sign-up / OTP / reset per IP-with-NAT; general `/api/*`; office `/api/office/*`; hooks host.
- Turnstile on log in, sign-up mobile challenge and password reset; verified server-side (`siteverify`).
- Bot protection: the plan's bot features on the player host, off for the hooks host.
- R2 buckets in the EU jurisdiction: `uploads` (private, presigned PUT only, lifecycle for rejected files) and `backups`.
- Cloudflare Access also gates SSH to the VMs; no public SSH.

### 10.3 Application security

- **Sessions:** 256-bit random tokens; only the SHA-256 is stored; looked up on every request (indexed); revocation is immediate.
- **Authorization:** each handler gets the actor from the session; each store query takes the actor's account ID or subtree. An endpoint × role test matrix covers object-level and function-level checks.
- **Input:** generated request types and validation from the OpenAPI schema; domain validation in services; parameterized SQL only (sqlc).
- **Passwords:** Argon2id (parameters tuned to about 250 ms on production CPUs, pinned in config, rehash at login when they change) + pepper from the keyring; minimum 8 characters (current frontend rule).
- **Codes and OTPs:** `crypto/rand`, stored as HMAC, short life, attempt limits, resend cooldown.
- **PII encryption (D4):** application-level AES-256-GCM envelope encryption for mobile, email, date of birth and address; mobile gets a blind index (HMAC of the normalized `+216XXXXXXXX`) for login and uniqueness. Names stay plaintext for staff search (trade-off; still encrypted at rest by the database). Keyring with key IDs and rotation; root keys from `sops`/`age` (shortcut: move to a KMS when the team grows).
- **Uploads:** presigned PUT limited to the declared type and size (≤ 10 MB, JPG/PNG/PDF); after upload the worker checks magic bytes and size before marking it submitted; reviewers get short-lived presigned GETs.
- **Headers** (SPA): CSP `default-src 'self'; script-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com [aggregator game origins]; connect-src 'self'; img-src 'self' data: [aggregator image CDN]; style-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`, plus `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy`. This needs the fonts the frontend now loads from Google (Big Shoulders, Barlow, Cairo) self-hosted — a frontend task.
- **Logging:** no passwords, codes, tokens or full mobiles (masked `+216 •• ••• 456`); request IDs everywhere.
- **Supply chain:** pinned modules, `govulncheck`, Renovate updates, image SBOM, signed images, `gitleaks` in CI.

### 10.4 Client IP and rate limits in the app

- Production trusts only `CF-Connecting-IP` (the origin is reachable only through the Tunnel). `X-Forwarded-For` and other client headers are ignored.
- App rate limits (PostgreSQL buckets), Recommended (confirm) defaults stored in settings: login per mobile 5 / 15 min and per IP 30 / 15 min; OTP sends per mobile 5 / hour (+ daily cap) and per IP; password reset per mobile 3 / day; code checks per staff session 5 failures / 10 min.

### 10.5 Provider callbacks

HMAC signature over the raw body + timestamp (reject skew > 60 s), provider IP allowlist at the edge, idempotency on the provider's transaction or event ID, strict schema, no redirects followed. mTLS where the provider supports it (Cloudflare mTLS availability on the plan: verify).

## 11. Infrastructure and operations

### 11.1 Environments

`local` (Docker Compose: PostgreSQL + fake providers) · `staging` (same shape as production, smaller; `staging.[DOMAIN]`, `office-staging.[DOMAIN]`, `hooks-staging.[DOMAIN]`; fake providers until real sandboxes) · `production`.

### 11.2 Production shape (R3, Recommended (confirm))

- 2 app VMs (api + a cloudflared replica each); worker processes on 2 VMs (co-located on the app VMs at launch, split if load tests ask); 1 small ops VM (telemetry collector). SSH only through Access.
- Managed PostgreSQL: primary + standby, private network only, TLS required, point-in-time recovery 14 days (OVHcloud *Production* plan; retention is fixed per plan — Decided by the user 2026-10-31, with staging on *Discovery*: 1 node, 2 days), `pg_stat_statements` on, `statement_timeout` and `idle_in_transaction_session_timeout` set.
- Daily logical dump encrypted with `age` to the R2 backups bucket, 90-day retention; quarterly restore drill.
- VMs: Debian stable, unattended security updates, nftables deny-all inbound, Docker Engine, containers non-root with read-only file systems.

### 11.3 Delivery

GitHub Actions (the repo is on GitHub): lint → unit → integration (testcontainers) → `govulncheck` → build image → SBOM → sign → deploy to staging on `main` → manual approval → production. Migrations run first as a one-off container and stay backward compatible (expand → deploy → contract) so the previous version keeps working during a rolling deploy. Rollback = redeploy the previous image tag.

### 11.4 Service levels (Recommended (confirm) targets, validated by load tests)

| Measure | Target |
| --- | --- |
| Availability (API, monthly) | 99.9 % |
| API p99 at origin, reads / writes | < 150 ms / < 300 ms (bet placement excluding the live delay) |
| Aggregator wallet callback p99 | < 100 ms |
| Price update to browser p95 | < 1 s |
| Capacity at launch | 10,000 concurrent users, 200 bets/s, 2,000 wallet callbacks/s, 10,000 SSE connections |
| RPO / RTO | ≤ 5 min / ≤ 2 h |

### 11.5 Observability and alerts

Dashboards: HTTP rate/errors/duration per route, database pool and slow queries, feed lag, settlement backlog, outbox backlog, wallet-callback latency, SSE connections, SMS sends and failures. Paging alerts: 5xx > 1 % for 5 min, readiness failing, reconciliation mismatch, feed disconnected > 60 s (affected markets suspend automatically), settlement backlog > 5 min, outbox dead letters, Tunnel replicas < 2, database replication lag > 30 s, backup failure, code-check lockouts.

### 11.6 Provider outages (behaviour)

Feed down → markets of affected events suspend; no bets on stale prices. Aggregator down → game launches answer `PROVIDER_UNAVAILABLE`; in-flight rounds settle when callbacks resume. Payment gateway down → deposits unavailable; pending withdrawals stay held. SMS down → OTPs and codes queue with retries; counter cash-outs are unavailable (the code can't reach the player).

## 12. Testing strategy

- **Unit:** money math, refs, settings, cashback calculator, settlement rules, cash-out formula, price rounding.
- **Integration (real PostgreSQL via testcontainers):** every store and service; ledger invariants; concurrency (parallel debits never overdraw); idempotency; the authorization matrix.
- **Property-based:** random posting sequences keep every invariant (sum zero, balances = sum of entries, floors).
- **Contract:** the OpenAPI file validates every handler's responses in tests; the frontend's existing Zod schemas (`sessionSchema`, `deviceConflictSchema`, `passwordResetSchema`) must accept the spec's examples.
- **Fake providers** (feed, aggregator, payment gateway, SMS) with scripted nasty cases: duplicates, out-of-order rollbacks, disconnects, corrections. Each real adapter must pass the same contract suite.
- **End to end:** Playwright against staging for the critical journeys (sign-up, login conflict, deposit, bet, cash-out code at the counter, cashback, owner send).
- **Load:** k6 against staging (targets in §11.4). **Security:** gosec, govulncheck, ZAP baseline, external penetration test before launch.

## 13. Frontend changes the backend requires

Generated API schemas and `money.ts` conversion; `Idempotency-Key` on money actions; Turnstile on log in, sign-up and forgot password; staff TOTP step, device-takeover SMS step, forced password change step; office hostname handling; `RequireRole` on player pages; error codes → EN/FR/AR messages; an SSE hook; every demo store (`wallet.ts`, `slip.ts`, `favourites.ts`, `counterStore.ts`, page `useState`s) replaced with TanStack Query calls; new screens: sign-up counter picker and mobile OTP step, owner creates super admin, proof-of-address review, password-reset queue (if manual), staff TOTP enrolment; self-hosted fonts. Listed per milestone in the plan.

## 14. Risks the user should know

1. **No ID checks anywhere (D5).** Age (18+) is self-declared and nobody is identified at cash-out except by SMS possession. Gambling regulators and anti-money-laundering rules usually require identity checks at sign-up and before payouts. Confirm with the licence holder and counsel before launch (O1).
2. **One IP per device (brief) on mobile networks.** Carrier NAT and network switches change IPs often, so players will be signed out frequently. The rule is kept as written; the frontend explains it (`IP_CHANGED`). Relaxing to the same network (ASN): Open O17.
3. **Data in the EU (D4).** Encryption protects the data but doesn't by itself make cross-border storage lawful; confirm under the Tunisian data-protection authority's rules (O2).
4. **Provider fit.** TND with 3-decimal minor units and RTP variants are selection criteria; a provider without them changes rules here.
5. **SMS dependency.** Sign-up, reset, codes and counter cash-outs all depend on SMS delivery and cost; caps protect the bill, and an SMS outage stops counter cash-outs.
6. **Single launch (D12).** Everything must be ready at once; staging, fake providers and the hardening milestone exist to make that safe.

## 15. Open decisions (each blocks the task named)

| # | Question | Blocks |
| --- | --- | --- |
| O1 | Licence, regulator `[LICENCE NUMBER & REGULATOR]`, the responsible-gambling and AML/KYC rules they require (incl. ID checks) | Launch (13.7) |
| O2 | Cross-border data storage permission | Production (13.1) |
| O3 | Odds feed `[Provider]` | Sports adapter (11.1) |
| O4 | Game aggregator `[Provider]` | Casino adapter (10.1) |
| O5 | Payment and SMS `[Provider]`s | Payments (9.1), SMS adapter (4.5) |
| O6 | Password reset: automatic or account-team queue | Task 4.10 |
| O7 | Who reviews proof of address (owner team or the player's counter) | Task 7.4 |
| O8 | Does cancelling a cash-out code bring back that day's cashback | Task 8.2 |
| O9 | ~~Verification deadline and what it blocks~~ — closed 2026-11-28: nothing blocks, no deadline | Task 7.4 |
| O10 | Cashback basis for sports: placement day or settlement day | Task 8.2 |
| O11 | Reality check vs the removed session timer | Task 7.5 |
| O12 | Bonus terms: wagering, conversion, expiry, welcome offers | Plan 12 |
| O13 | Cash-out margin, max stake, max payout, live delay values | Task 11.5 |
| O14 | Virtuals: aggregator feed + our UI, or provider iframe | **Closed 2026-11-23: virtuals dropped** |
| O15 | Online withdrawals: provider payout API or owner queue | Task 9.4 |
| O16 | Geo restriction (Tunisia only for players?) | Task 2.2 |
| O17 | Relax "one IP per device" to same network? | Task 4.8 |
| O18 | `[DOMAIN]`, staff emails and count — identity source answered 2026-10-31: Access **email one-time PIN** to listed addresses | Task 2.2 |
| O19 | ~~Hosting vendor and Cloudflare plan~~ — answered 2026-10-31: OVHcloud France, Cloudflare Business, staff on `office.[DOMAIN]` behind Access | — |

## 16. Glossary

**Millime** — 1/1000 TND. **Float** — a counter's e-money balance used for top-ups. **Drawer** — physical cash at a counter. **Hold** — money reserved for a code or a pending withdrawal. **Seamless wallet** — the aggregator debits and credits our wallet per round. **Settlement / resettlement** — paying a bet from results / correcting it after a result change. **Tunis business day** — 00:00–24:00 Africa/Tunis. **Turnstile** — Cloudflare's bot check for forms. **Access** — Cloudflare's identity gate for staff apps. **Tunnel** — outbound-only connector from origin to Cloudflare.
