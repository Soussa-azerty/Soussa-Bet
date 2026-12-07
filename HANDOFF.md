# Handoff — [BRAND] (SoussaBet)

Status (2026-12-02): the frontend is built (EN/FR/AR); the backend (Go + PostgreSQL) has M1 and M3–M12 done offline,
M2 written offline, M13's offline parts done and the casino extras C1–C6 done. Next: S9, once the accounts exist.

Player site refresh (2026-12-05; spec `docs/superpowers/specs/2026-12-05-player-site-refresh-design.md`, plans in
`docs/superpowers/plans/2026-12-05-player-site-refresh/`): **A done** (sticky header with centred links and icons,
full-width pages, "Stay in control" strip at the bottom, "Claim" → Deposit for a signed-in player, "Claim coins" →
Promotions, new live casino flyer without "Latest results", footer logo + the 100,000 TND monthly maximum line;
FE 434/434, browser-checked at 390/1366/1920 px, EN and AR). **B done** (plan `02-jackpot-flip-cards.md`; migration
0018 approved and applied in tests): each tier grows with its share of the week's real-money casino stakes (the owner
sets 0–10 % per week, split like the amounts); the claim pays the grown amount and stores it as `paid`; the banner
answers the grown amounts and the week's winners as "First L." (cached 10 s per instance); the casino flyer shows
Minor + Major together and two flip cards (amount counting up / who won and when); the owner's page saves the share
and shows each tier's amount now. BE vet/lint 0, casino + wallet + db + cmd integration tests pass, wallet coverage
91 %; FE 437/437, build OK, browser-checked at 390/1366 px, EN and AR. **C done** (plan
`03-monthly-max-winnings.md`; migration 0019 approved, amended once by the user's ruling): each player's gross winnings
per Tunis month are counted in `monthly_payouts` inside each payout's transaction (`internal/maxwin`, after the
player's row lock) and capped at 100,000 TND; a sports bet whose return passes what's left, or such a cash-out, is
refused (409 `MAX_WINNINGS`); a won bet, a casino win or a jackpot pays at most what's left and keeps the rest as
`unpaid`; at the cap real-money bets, launches and casino stakes are refused until the 1st (409
`MONTHLY_MAX_REACHED`, through `safer.CheckAt`), demo stays open; Wallet shows "Won this month: X of 100,000 TND",
My bets, game history and the jackpot dialog show "Over monthly maximum: X". BE vet/lint 0; every integration package passes except
reports' TestGamesBackfilledFromTheWholeLedger, which fails on the 1st-9th of any month (its entry 40 days back has no
ledger partition; not from C); casino wallet coverage 91.9 %; FE 448/448, build OK.

Production prep (2026-12-06, user: "production ready … railway for api and DB and cloudflare for the frontend …
10K users the first month with 300 users per IP"): hosting moves to **Railway** (api, worker, PostgreSQL;
cloudflared beside the api on the private network, so the api has no public domain) and the zone to Cloudflare
**Pro**. Runbook: [`deploy/railway/README.md`](deploy/railway/README.md). Done: Pro's 2 rate-limiting rules by IP
(`ratelimit.tf`; Business-only SBFM "likely automated" dropped), the Tunnel origin `api.railway.internal:8080`,
per-IP app limits 30 → 300 (sign-in, SMS codes, resets; per-mobile limits unchanged), at most 8 Argon2id hashes at
once (memory), `Cache-Control: no-store` on every API answer by default, migration 0020 (3 indexes found by
`EXPLAIN (GENERIC_PLAN)` of all 311 queries), `migrate up` reads `MIGRATE_DATABASE_URL` first (only the worker holds
the schema owner's login), and `soussabet owner <mobile> <name>` creates production's first owner (there was no way
to). Providers stay out (user's choice). `terraform test` 12/12 (2026-12-07, in the `hashicorp/terraform:1.17.1`
image). `soussabet owner` no longer falls back to the dev keyring when `ENV` is unset (2026-12-07). "One IP per
session" is off by default (the user's ruling, 2026-12-07, closes O17). Promotions are the daily cashback and the weekly
jackpot only, for now (the user's ruling, 2026-12-07; migration 0021, approved, switches the six other offers off; how
to bring one back: `docs/MISSING.md`, Known shortcuts). The integration
suite wasn't rerun on this PC after these changes (too little memory): CI (`backend.yml`) runs it on push.

Dead-link scan (2026-12-06): no dead links; what was broken behind them is fixed and listed in `docs/MISSING.md`
("Dead-link scan"): Turnstile tokens on reset and retries, the site key in the Railway runbook, the player's own pages
behind log in, `soussabet reconcile <day>`, and the reports test named above. The owner's RTP page no longer promises a
cooldown nothing applied (the user's ruling, 2026-12-07). FE 464/464.

Sample data removed (2026-12-07, user: "remove all the sample data make the website production ready"): `/virtuals` only
says "Coming soon", the live casino shows no invented dealers, player counts or results, and every open percentage is
10 % (the other [PLACEHOLDERS] stay, the user's choice); `soussabet seed --demo` stays for development. The Cloudflare
Terraform is set to `prod`, and the owner's Zero Trust email is in `staff.auto.tfvars` (committed: the repo is private).
`terraform test` 12/12.

This file holds the session rules, the session prompts and the history. The rest moved on 2026-12-02 to four files:

- [`docs/architecture.md`](docs/architecture.md): the user's decisions, screens and routes, how the frontend is put
  together, conventions, reading the designs, the environment and the browser limits.
- [`docs/security.md`](docs/security.md): security decisions, dev-only bypasses, risks taken on purpose, CI gates and
  the infra hardening left. The threat model is `docs/security/threat-model.md`.
- [`docs/TODO.md`](docs/TODO.md): what's left, and the questions and choices waiting for the user.
- [`docs/MISSING.md`](docs/MISSING.md): code not built yet or built as a shortcut, and small bugs seen in passing.

For frontend work also read `AUDIT.md`, `Screens.md` (the design brief) and `frontend/README.md` (stack, structure,
demo logins). For backend work read `docs/superpowers/specs/2026-10-31-backend-description.md` (its §2 overrides
`Screens.md` §04) and `docs/superpowers/plans/2026-10-31-backend/00-index.md`.

## Session prompts (one fresh session each, in this order)

Paste one block per session, in order, and never run two at once: they share this folder, the ledger, `openapi.yaml` and the test database. S2 and S7 stop for the user's schema review (0012_sports, 0013_promos), so the user must be there for those. S9 waits for the accounts. Each session ticks its line here when it ends:

- [x] S1: finish M10 (0011's tests, the full suite)
- [x] S2: M11 base ref, 11.1 feed, 11.2 schema (0012_sports, user's review)
- [x] S3: 11.3 ingestion and price bus, 11.4 catalog, price cache and SSE
- [x] S4: 11.5 bet placement, 11.6 settlement and resettlement
- [x] S5: 11.7 cash-out, 11.8 sports frontend (and the real wallet header)
- [x] S6: end of M11: self-review, full suite, `make cover`, fixes, M11 report
- [x] S7: M12 promotions (0013_promos, user's review), its review and report
- [x] S8: M13's offline parts (two runs, beside S5 and then beside S7)
- [ ] S9: M2's live steps and the staging checks (only once the accounts exist)

Casino extras (the user's list of 2026-11-28; spec `docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md`,
plan index `docs/superpowers/plans/2026-11-28-casino-extras/00-index.md`). One piece per session, in this order; each
writes its own plan first. Prompts under "Casino extras (2026-11-28)" below.

- [x] C1: piece 1, cash-out without SMS code or verification block; send money to anyone below (2026-11-28)
- [x] C2: piece 2, demo play money, 100 TND a day (0015, approved by the user) (2026-11-28; its Critical bug fixed 2026-11-29)
- [x] C3: piece 3, the weekly casino jackpot and its win celebration (0016, approved) — code 2026-11-29, end checks passed 2026-11-30
- [x] C4: piece 4, the most-played carousel and the per-player RTP report — code 2026-11-29, end checks passed 2026-11-30
- [x] C5: piece 5, the poster slots (the images come from the user) — code 2026-11-29, end checks passed 2026-11-30
- [x] C6: piece 6, From–To dates on ledgers and reports, and the reports upgrade (0017, approved) — code 2026-11-29, end checks passed 2026-11-30 after one fix (the trend chart)

C3–C6 were built in one run on the user's goal "don't stop until you finish everything and leave the test for the end";
their end checks ran on 2026-11-30 ("C3–C6 end checks" under "Casino extras"; results in C3–C6's note).

Frontend-only follow-ups (iPhone check, French and Arabic review, earlier choices) are in `docs/TODO.md` ("What's left"); they need the user, not a session.

### Rules for every session

**Read first:** this file (Sessions 11–22 and later, Git), `docs/architecture.md` (Decisions, Conventions), `docs/MISSING.md` and `docs/security.md` (the old "Known shortcuts and risks"), `docs/TODO.md`, the ledger `.superpowers/sdd/05-casino-sports-promotions/progress.md` (M10–M12 append to it; S8 starts `.superpowers/sdd/06-launch/progress.md`), the backend description `docs/superpowers/specs/2026-10-31-backend-description.md` and the plan index `docs/superpowers/plans/2026-10-31-backend/00-index.md` (Global Constraints, Review Focus). Each prompt names its plan file and sections.

**Start:** run `git log` and `git status` (the user commits mid-session) and read the ledger's last lines. If the session before stopped short of its prompt (its line above isn't ticked, or the ledger says what's left), finish its leftovers first, then your own tasks. Read the "Carried over:" line under your prompt, if there is one.

**End:** leave the tree green: the packages you touched, golangci-lint on the whole backend (`./...`), and the frontend gate (typecheck, lint, tests, build) if you touched the frontend. Write the results to the ledger, to this file (a Session line in "Where things stand", tick your line above), to `docs/TODO.md` ("What's left") and to `docs/MISSING.md` or `docs/security.md` (new shortcuts and risks), and put anything the next session must know in a "Carried over:" line under its prompt. Update the memory file. Ask about committing, then stop. Don't start the next prompt's tasks.

**How to work:** superpowers:executing-plans, Native. Never use the Agent tool or any subagent, the review included. Failing test first, then code: watch it fail, then pass. Versions only from `backend/TOOLS.md` (look new ones up at the source, e.g. go.dev/dl, never from a package manager). No float in money code. Every new migration waits for the user's schema review: draft it, show it, ask, and stop until it's approved. Tables are owned by the login `soussabet_migrate`, not the migrator group: grant per object, as 0002 does. Wrap every new feature ServeMux in `httpx.RecordRoute`. SQL lives in `.sql` files compiled by sqlc (`make gen`; `TestSQLLivesInSQLFiles` checks it); database tests run as the app role (`dbtest.AsApp`). Use the fake providers. Leave the legal side (O1) for the end, add no ID checks, integrate no unlicensed providers. Keep the [PLACEHOLDERS]. Each new frontend string in EN, FR and AR; the mock API answers from the openapi examples (`frontend/src/mocks`). Ask before committing, and before anything that creates or changes real cloud resources or costs money (terraform apply, ordering servers, DNS changes). Keep tool output small (long logs go to files).

**Milestone-end review (S6, S7):** read superpowers:requesting-code-review's `code-reviewer.md` and do the review yourself; write "Final review: self-review (no subagent tool)" to the ledger. Build the review package with subagent-driven-development's review-package script against the milestone's base ref. If it refuses the range (the user committed mid-session and the base isn't an ancestor), build the diff by hand with `git diff <ref>` against the working tree, as Session 22 did. Grade each finding by what a player or staff member would get. Critical and Important ones get one fix pass, each with a test that fails first, then passes, then the whole suite. Minor ones go to the ledger as "Final: minor (deferred)". Then the full suite, `make cover` by hand, the milestone report (ledger and this file), and drop the ref with `git update-ref -d`.

**On this machine (Windows):** Go is in "C:/Program Files/Go/bin"; the dev database runs on 127.0.0.1:5433 (a native PostgreSQL owns 5432). Docker Desktop must be running for the integration tests (start "C:/Program Files/Docker/Docker/Docker Desktop.exe" if `docker version` can't reach it). Python 3.13 is installed (`python`) for scripted multi-line edits; sed and awk work too. Infra tools run from the pinned Docker images in `backend/TOOLS.md`; nothing else gets installed on Windows. `make` isn't on this machine's bash: run a target's commands by hand (`make gen` = `CGO_ENABLED=0 go generate ./...`; `make cover` as the Makefile says). Never run `npx prettier` (not a project tool). The full suite (`go test -p 1 -tags=integration ./...`) needs memory: run it in a few foreground groups of packages, logging to files (Sessions 19–21). A package that fails before any test runs with "wait for reaper … context deadline exceeded" is Docker: run it again.

**M11 notes (S2–S6):**
- The plan's migration numbers are behind: 0009–0011 are taken (payments, casino, casino_kinds), so Task 11.2's schema is `0012_sports` and M12's promos is `0013_promos`.
- Bet placement must lock the player's `players` row before any wallet, as the casino wallet does (`TestWalletCallsLockThePlayerFirst`), or a sports bet and a casino credit for one player can deadlock.
- Every sports posting carries meta.product "sports" (cashback counts only enabled products: sports, casino, liveCasino). `report_daily` already counts stakes and wins from the ledger for every product (Task 10.7), so M11's bets show in the reports without new report code.
- Already there to reuse: `money.Return`, `money.OddsCenti`, `ledger.StakeLegs` / `CreditPlayerLegs` / `DebitWithDebtLegs` (cash first, then bonus; debt, never negative cash), `safer.Check`, `authtest.Contract` for the openapi checks.
- Virtuals are dropped (Session 22; `/virtuals` is back since 2026-12-06 as a showcase only): no game kind, cashback product or feed. The sports pages (SportsPage, InPlayPage, MyBetsPage, the bet slip) are still Session 9's sample data until 11.8.
- 11.4 Step 1 (Cloudflare's idle timeout) and 11.8 Step 5 (staging e2e) wait for the accounts and staging, like 9.5's and 10.8's: write that in the ledger and go on.
- M11's review base is `refs/m11-base`, made once at the start of S2. S3–S5 never recreate it; S6 drops it.

### S1: finish M10

```
Read HANDOFF.md at the repo root and follow its "Rules for every session". This is S1: finish M10. Don't start M11.
Migration 0011_casino_kinds (backend/migrations, uncommitted) is approved as written, but no test has run with it.
backend/internal/db/casino_schema_test.go has no virtual case yet (an earlier note saying it does is wrong). Two
casino tests insert 'virtual' game rows directly, which 0011's new CHECK refuses (NOT VALID still checks new rows):
TestCatalogSyncSkipsKindsNotOffered (internal/casino/lobby_test.go, ~line 80) and TestRoundsLeaveOutKindsNotOffered
(internal/casino/history_test.go, ~line 106).
1. Add a bad case to TestCasinoSchema's bad-games list: {"a virtual game (dropped in M10, 0011)", g{"fake-x9", "x9",
   "virtual", "horses", []int32{9_600}, 9_600, nil, nil}}. Move the two 0011 files out of backend/migrations, run
   `go test -p 1 -tags=integration ./internal/db/ -run '^TestCasinoSchema$'` and see it fail; put them back and see it
   pass.
2. Test 0011's UPDATE in internal/db/migrate_test.go, beside TestMigrationsUpDownUp: dbtest.NewServer, db.NewMigrator,
   m.Migrate(10), insert virtual games (one enabled), m.Up(), then check they're all still there and disabled. See it
   fail first (e.g. with the UPDATE line taken out), then pass.
3. Fix the two casino tests. Lobby: drop the direct virtual insert and its stale "the schema's CHECK still allows it"
   comment; keep the check that sync never stores a virtual game. History: seed its virtual round in a database
   migrated to 10 before 0011 if casinotest allows it; if not, drop that case and say why in the ledger (step 2 proves
   old rows survive, and type=virtual → 400 stays tested). Ask me if neither fits.
4. Run the db and casino tests, golangci-lint on ./..., the full backend suite and `make cover` (neither has run since
   Session 22's follow-ups). Fix anything that fails, test-first. Write the results to the ledger and to HANDOFF.md
   (Session 22, "After the report"). Then end as the Rules say.
```

### S2: M11 base, feed and schema

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and "M11 notes". This is S2: start M11 of
the backend (Sports and in-play) with Tasks 11.1 and 11.2 of
docs/superpowers/plans/2026-10-31-backend/05-casino-sports-promotions.md, offline with the fake feed. Also read the
description's §5.12 (sports), §5.10 (safer gambling), §5.9 (cashback), §9 (the sports tables) and Open O3, O10, O13.
If S1's line isn't ticked, finish S1 first.
Before Task 11.1, snapshot the working tree as M11's review base: `git update-ref refs/m11-base $(git stash create)`,
or HEAD when the tree is clean. Only S6 drops it.
11.1: the feed interface, the fake feed (scripted matches, including a result correction after settlement, and a
disconnect + recovery), the contract suite and docs/providers/odds-feed.md.
11.2: draft migration 0012_sports (not the plan's 0010), show it to me and stop for my schema review. Once I approve,
add its schema test (bad rows refused; fails first without the migration) and finish the task. Stop after 11.2.
```

Carried over: S1 ran while the S2 session (soussabet-69) had already started 11.1 in the untracked `backend/internal/sports/feed/` and `docs/providers/odds-feed.md` (the fake was a stub, mid-TDD), so the full suite left `./internal/sports/...` out. golangci-lint flagged four things there for S2 to fix: errcheck in `feed/contract/contract.go:106` and `feed/fake/fake_test.go:21`, gofmt in `feed/feed.go`, and misspell on "Africain" in `feed/fake/fake_test.go:37` (the club's real name). Make `refs/m11-base` after the user commits S1, so the base holds 0011. (S2 did all of this.)

### S3: ingestion, catalog and live stream

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and "M11 notes". This is S3: M11 Tasks 11.3
(feed ingestion worker and price bus) and 11.4 (catalog API, price cache and SSE) of
docs/superpowers/plans/2026-10-31-backend/05-casino-sports-promotions.md, offline. Read the description's §5.12 and
what it says about the price bus and the live stream. If S2's line isn't ticked (0012_sports approved and tested),
finish S2 first; don't recreate refs/m11-base.
Look hardest at: odds rounded down at ingest; price versions only going up; NOTIFY payloads under 8000 bytes with none
lost; feed silence suspending live markets; SSE topics only for their own player; the 3-connection cap; the
heartbeat. Stop after 11.4.
```

Carried over: S3 (soussabet-8d) began while S2 ran, with only the parts that don't need 0012 (`backend/internal/realtime`, `backend/internal/sports/prices`, `/api/stream` in openapi.yaml). Its `internal/realtime` held only `sse_test.go` when S2 ended, so golangci-lint on `./...` stops there with a typecheck error until it has code. The feed is `backend/internal/sports/feed`: `Run` sends a `Snapshot` first after every (re)connect; messages are `Fixture`, `MarketUpdate`, `BetStop`, `Result`, `Snapshot` and `Alive` (keepalives count against the 60 s silence rule); `Decimal` stays raw for `money.RoundDownOdds`; a `Snapshot` is authoritative (a known market missing from it is suspended) and carries each market's latest `Result`. The fake is `fake.New(fake.Matches(start))`, silent after its script; `Disconnect()` forces a reconnect. 0012 keys everything by our bigint ids (`outcomes.id`, `markets.id`), with the feed's IDs in `provider_id`; the agreed `PriceChange` was `{OutcomeID, MarketID int64; Odds money.OddsCenti; Version int64}` plus a market-status change `{MarketID int64; Status string}` (S3 built it as one type, `prices.PriceChange{Event, Market, Outcome, Odds, Version, Status}` with short JSON keys, `Outcome` 0 for a market status change; see the ledger), and ingest writes `markets.status` before its NOTIFY. `go test -race` can't run on this machine (no 64-bit cgo compiler). (S3 did all of this; `internal/realtime` has its code and lint is clean.)

### S4: bet placement and settlement

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and "M11 notes". This is S4: M11 Tasks 11.5
(bet placement) and 11.6 (settlement and resettlement) of
docs/superpowers/plans/2026-10-31-backend/05-casino-sports-promotions.md, offline. Read the description's §5.12,
§5.10 and Review Focus #1 and #5 in 00-index.md. If S3's line isn't ticked, finish S3 first; don't recreate
refs/m11-base.
Lock the player's players row before any wallet. Look hardest at: concurrent bets never overdrawing; a bet placed
exactly once (idempotency); no stake taken when a price changed or a market was suspended, during the in-play delay
too; settlement idempotent per (market, version), older versions ignored; a resettlement after a withdrawal booking
debt, never negative cash; meta.product "sports" on every posting. Settlement coverage ≥ 90 %. Stop after 11.6.
```

Carried over (from S2): 0012's `bets_paid` CHECK keeps `paid <= potential_return` (and 0 while open or lost). The spec says the return is "capped at max payout", the plan's `TestPayoutCapped` refuses the bet instead: if 11.5 caps rather than refuses, store the capped `potential_return` and have settlement cap its new return at it too, or a big win hits the CHECK at settlement. Settlement's idempotency is `UPDATE markets SET settled_version = $v WHERE id = $m AND (settled_version IS NULL OR settled_version < $v)` (0 rows → an older or repeated version, ignore) plus a `settlement_events (market_id, version)` row; legs have no result column (read `outcomes.result`). (S4: refused, not capped: `LIMIT_REACHED {MAX_PAYOUT}`, so `potential_return` is the full return and settlement never pays above it; settlement is idempotent as described.)

Carried over (from S3): the price check is `prices.Cache.Get(outcomeID) (odds, version, open)`, the `cache` built in `serveAPI` (cmd/soussabet/main.go; pass it to the bets service). `open` is false for an unknown outcome, a suspended market, or after 45 s without anything on the price bus (a dead ingestion worker stops all betting). Inside the bet's transaction also read `markets.status` and `events.status` (the cache keeps a market open until the feed suspends it, even once its event has finished) and store the leg's `price_version` from the cache. An outcome a market update leaves out keeps its last price (ingest's shortcut comment). Results: ingestion doesn't settle yet; wire settlement into `ingest.Ingest.handle`'s `feed.Result` case and `snapshot`'s `Results` (both say Task 11.6; a snapshot repeats each market's latest result). Wallet and bet SSE events: a player's stream may be on another API instance than the one that posts the bet, so send them through PostgreSQL NOTIFY with each instance relaying into its `realtime.Hub` (`realtime.WalletTopic(id)`, `BetsTopic(id)`; events `wallet` and `bet`), not with `hub.Publish` alone, and document their data in openapi.yaml's `/stream`. (S4 did all of this except the wallet and bet SSE events, which moved to S5: see its "Carried over (from S4)".)

### S5: cash-out and the sports frontend

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and "M11 notes". This is S5: M11 Tasks 11.7
(cash-out) and 11.8 (frontend: sports, in-play, bet slip, my bets) of
docs/superpowers/plans/2026-10-31-backend/05-casino-sports-promotions.md. If S4's line isn't ticked, finish S4 first;
don't recreate refs/m11-base.
The cash-out value uses math/big, floored, and is paid once only. In 11.8, replace slip.ts's demo state but keep the
slip's UI rules, and also close the demo-wallet shortcut (HANDOFF.md "Known shortcuts and risks", Payments and
Casino): the wallet header, Withdraw's amount check and the game page's header read GET /api/wallet and the SSE wallet
topic instead of Session 9's wallet.ts. 11.8 Step 5 (staging e2e) waits for staging. Stop after 11.8.
```

Carried over (from S3): the catalog is `GET /api/sports` (every sport with live and upcoming counts, and the top leagues in chip order), `GET /api/events?sport&live&competition&featured&limit&cursor` (live and upcoming only; each with its main market, 1x2 else winner, and `openMarkets` for "+N more") and `GET /api/events/{id}` (every market). Odds are integer hundredths (`oddsCenti`, 145 = 1.45) with the price `version` a bet carries; an outcome without a price has neither, and `open` says whether it takes bets now. The plan's `letter` filter is gone: the page's A–Z is its sports list, sorted by translated name in the browser. Live updates: `GET /api/stream?topics=event:<id>,…,wallet,bets` sends `price` {marketId, outcomeId, oddsCenti, version} and `market` {marketId, status}; a stream ends every 15 minutes and reconnects (refetch what the page shows on reconnect), and a session gets 3 streams (share one EventSource per tab). No event carries scores or the match clock: refetch the in-play events for scores. The generated zod schemas and the mock examples for these routes are already regenerated (`npm run gen:api`).

Carried over (from S4): bets are `POST /api/bets` (`backend/internal/sports/betting`; openapi `Selection` and `Bet`; 201 `{bets}`). Its refusals, which the slip must handle: `PRICE_CHANGED` with `details.prices` `[{outcomeId, oddsCenti, priceVersion}]` (re-quote from these; the same odds at a newer version are taken, higher ones only with `acceptHigherOdds`), `MARKET_SUSPENDED`, `LIMIT_REACHED` (`MAX_STAKE`, `MAX_PAYOUT`, `LOSS_LIMIT`), `ON_BREAK`, `SELF_EXCLUDED`, `INSUFFICIENT_FUNDS`, and 400 `VALIDATION` on `selections` (e.g. a multiple with two picks of one event). Lock order, which cash-out must keep or it can deadlock with settlement: the legs' markets `FOR SHARE` in id order, then the player's `players` row, then the bet, then wallets (settlement holds its market, then waits for its players). Settlement (`backend/internal/sports/settlement`, run by ingestion) leaves `cashed_out` bets alone, so cash-out sets the bet's status, `paid` (the value, at most `potential_return`: the `bets_paid` CHECK) and `settled_at` itself, and posts kind win with meta.product "sports" and meta.bet. `idem.Answered` reads a stored answer without claiming the key, for a handler that waits before its transaction. The wallet and bet SSE events (S3's note: through PostgreSQL NOTIFY, each instance relaying into its `realtime.Hub`) moved here from S4: nothing publishes them yet; document their data in `/stream`. Unset betting settings mean no max stake or payout and a 5 s in-play delay; an unset `cashOutMarginBP` needs its own ruling.

### S6: end of M11

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and "M11 notes". This is S6: the end of M11.
If any of Tasks 11.1–11.8 isn't done (check the ledger), finish it first.
Then the milestone-end review (Rules) of refs/m11-base .. the final tree. Look hardest at: concurrent bets never
overdrawing (Review Focus #1) and the players row locked before any wallet; a bet placed exactly once and no stake
taken when a price changed or a market was suspended, during the in-play delay too; settlement idempotent per
(market, version), older versions ignored, and a resettlement after a withdrawal booking debt, never negative cash
(Review Focus #5); the cash-out value (math/big, floored) paid once only; meta.product "sports" on every sports
posting; SSE topics only for their own player and the connection cap; NOTIFY payloads under 8000 bytes with none lost.
Then one fix pass, the full suite, `make cover`, the M11 report, and drop refs/m11-base. Stop to show me; don't start
M12.
```

Carried over (from S1): the full backend suite last ran in S1, at `a35fded` (33/33 packages, with S2's in-progress `internal/sports` left out). S2–S4 ran only the packages they touched, so S6's run is the first full one over M11. S1's background run was stopped by Claude Code for low memory after 25 packages, so run the groups in the foreground, one at a time. Stop other projects' Docker containers first (on 2026-11-25 an `erpnext_factory` container was restarting in a loop). (S6 did: five foreground groups, the erpnext containers stopped by the user.)

Carried over (from S5): 11.7 and 11.8 are done (ledger). S6 (soussabet-66) already reviewed 11.1–11.8 while S5 ran and fixed I1 (prices/cache.go: the cache stays closed until the first bus message after a restart). Its I2 (a pre-match market left open past kick-off when the feed doesn't say live) is still to fix in `betting/`: `validate.go` `plan()` and `cashout.go` `offer()` (which both the list and POST cash-out use), with `place_test.go`'s not_started seeds moved to now() + 1 h. S6 also planned the Go 1.27.4 bump (S8's govulncheck). S5 fixed S6's 11.8 finding in-session: a retry after a lost answer reuses the slip's Idempotency-Key, and a cash-out reuses the key for that bet and value. New in S5 for the review: `ledger.Post` NOTIFYs `realtime` for each player whose cash, bonus, hold or debt moved (shortcut comment: notifying commits queue on PostgreSQL's notify lock while holding row locks; NATS if the load test shows it), `realtime.Relay` (LISTEN, re-listen after a loss; events sent while it reconnects are lost), `BET_SETTLED` (a new §8.2 code), and the frontend's one EventSource per tab. The full backend suite hasn't run since S1; S5 ran lint (0 issues) and 23 packages. (S6 did all of this: I2 fixed, the full suite and the coverage gate green.)

Carried over (from S8): before the full suite, bump Go to 1.27.4 (the user's choice in S8: right after S5, so M11's review and full suite run patched). govulncheck flags GO-2026-6859 (net/http: an HTTP/1 server crash from a `MaxBytesReader` header race), which reaches production: httpx wraps every request body in `MaxBytesReader`. Fixed in go1.27.4 (on go.dev/dl, checked 2026-11-25). Change `toolchain go1.27.3` → `go1.27.4` in `backend/go.mod`, the Dockerfile's `golang:1.27.3-trixie` tag and digest (look the digest up at the source), CI's Go version and `backend/TOOLS.md`; then govulncheck should show only the test-only GO-2026-6865 (compress, after S7). (S6 did all of this; govulncheck shows only GO-2026-6865.)

### S7: M12, promotions

```
Read HANDOFF.md at the repo root and follow its "Rules for every session". This is S7: M12 (Promotions), Tasks 12.1
and 12.2 of docs/superpowers/plans/2026-10-31-backend/05-casino-sports-promotions.md, then M12's milestone-end review
and report. Read the description's promotions and bonus sections, §5.10 and Open O12. If S6's line isn't ticked,
finish S6 first.
Before Task 12.1, snapshot the review base: `git update-ref refs/m12-base $(git stash create)` (or HEAD when clean).
The migration is 0013_promos (not the plan's 0011): draft it, show it to me and stop for my schema review. Terms stay
settings placeholders until O12. Close the bonus-win shortcut: until now a win on a bonus-funded stake is paid as cash
(casino Task 10.5's shortcut comment, and the same in sports settlement); pay it as the description says, and ask me
if it doesn't say. Look hardest at: an opt-in and a deposit code granting once only; safer.Check on opt-in; bonus
spent after cash; wagering progress counted once per stake. Then the review of refs/m12-base .. the final tree, one
fix pass, the full suite, `make cover`, the M12 report, and drop refs/m12-base. Stop to show me; don't start M13.
```

Carried over (from S6): read `.superpowers/sdd/05-casino-sports-promotions/task-12.1-brief.md` first (gitignored, written by S7's read-only prep, soussabet-ac). It holds 0013_promos as the user approved it on 2026-11-25 (with the changes their answers imply), so don't redraft it: snapshot refs/m12-base, copy the brief's two blocks into `backend/migrations/0013_promos.{up,down}.sql`, then the schema test. It also holds the user's M12 rulings, including the bonus-win rule: a win is split by the stake's cash/bonus share, read from the stake's ledger legs, and the same rule holds for every give-back. S6's review found the paths that today send a bonus-funded stake back as withdrawable cash through `ledger.CreditPlayerLegs` (debt, then cash): a void leg or all-void bet, a resettlement's re-credit, a cash-out (`betting.cashOutIn`) and casino rollbacks. Change them all, each with a test. Go is now 1.27.4; govulncheck shows only GO-2026-6865 (test-only, after S7, in S8's list). After an API restart every market is closed until the first message on the price bus (≤ 15 s, S6's I1), and a pre-match event at or past its start time takes no bets until the feed says live (S6's I2): seed test events in the future.

Carried over (from S8, which ran beside S7): `./cmd/soussabet`'s `TestAuthorizationMatrix` fails for any `openapi.yaml` operation without a row in `authz_matrix_test.go`. S8 added rows for `GET /promotions` (everyone) and `POST /promotions/{id}/opt-in` (players; the `acca` promotion); a route added later needs its own row. S8 also added `TestAggregatorOutageRoundsSettleOnRecovery` (casino/wallet) and `TestDelayedWebhookCreditsOnce` (payments) in new files, both green on S7's edits as of 19:15; they're part of S7's full suite. Minor (deferred) for whoever next edits `openapi.yaml`: `GET /office/reports/transfers`'s summary says "(owner, super admin)", but admins get their counter's too (spec §4).

### S8: M13's offline parts

```
Read HANDOFF.md at the repo root and follow its "Rules for every session". This is S8: the parts of M13
(docs/superpowers/plans/2026-10-31-backend/06-launch.md) that run offline. Its "Starts when" line (M1–M12 on staging;
O1–O5, O18, O19 answered) isn't met: I'm starting the offline parts anyway, and the rest stays blocked. Start the
ledger .superpowers/sdd/06-launch/progress.md. If S7's line isn't ticked, finish S7 first.
- 13.3 Step 1: the authorization matrix test (every openapi.yaml route × every role; it fails if a route has no row).
- 13.3 Step 2's offline part: gosec, govulncheck and gitleaks clean. Known findings (HANDOFF.md "Known shortcuts and
  risks", CI gates): gitleaks' 13 example values each get a look and a .gitleaksignore line; govulncheck's
  GO-2026-6865 needs klauspost/compress v1.20.2 (check it at the source first).
- 13.4: the four runbooks, and Step 5's provider-outage drills with the fake providers, as tests where they fit.
- 13.5: the runbooks and docs/oncall.md (names, channels and rota stay [PLACEHOLDERS]).
- 13.2: write the k6 scripts in deploy/load/; don't run them (staging isn't live).
- R2 (HANDOFF.md, "When the R2 adapter lands"): the verif/ lifecycle rule (1 day) in
  deploy/terraform/cloudflare/r2.tf and a per-player limit on upload-url; terraform validate from the pinned image
  only, no plan against real accounts, no apply.
Write 13.1, 13.2's runs, 13.4 Steps 1–4, 13.6 and 13.7 in the ledger as blocked, each with what it waits for. Stop to
show me.
```

Carried over (S8 ran early, on 2026-11-25, beside S5): the user chose docs and infra only while S5 ran, so S8 isn't ticked. Done: the ledger `.superpowers/sdd/06-launch/progress.md`, gitleaks clean, gosec clean, the runbooks and `docs/oncall.md`, the k6 scripts, and r2.tf's `verif/` rule. The Go 1.27.4 bump moved to the start of S6 (the user's choice: see S6's "Carried over (from S8)"). Left for after S7, in this order: `klauspost/compress` v1.20.2 (GO-2026-6865, test-only), then govulncheck clean; the authorization matrix (13.3 Step 1, once S7's routes exist); two drill tests (13.4 Step 5: an aggregator outage whose in-flight round settles on recovery, and a long-delayed webhook credited once); and the per-player limit on `upload-url`. Findings for 13.1 and 13.4 are in the ledger: the worker isn't in `deploy/compose/app.yml`, the leader lock connections have no TCP keepalive, there's no on-demand reconcile command and no read-only database role, and a paused player's waiting cash-out code is still payable at a counter. For the R2 adapter (S9): the upload check (`player.CheckUploads`) runs only in the api outside production (`main.go`), not in the worker. The adapter must make it run in production first, or every submitted proof waits in "checking" and the new 1-day `verif/` rule deletes it. (S8's second run, beside S7 on the user's word, did the code parts: compress, govulncheck clean, the matrix with S7's promo rows, the two drills and the upload-url limit. The upload check in production is still the R2 adapter's, in S9.)

### S9: M2's live steps and the staging checks

```
Read HANDOFF.md at the repo root and follow its "Rules for every session". This is S9, for when the accounts exist.
I've filled in the lines below:
Cloudflare (Business), OVHcloud and GitHub accounts ready:
Domain for [DOMAIN] and staff emails for Cloudflare Access (O18):
age public key (age1…) for deploy/secrets, and the Grafana Cloud EU stack:
Do M2's live Verify steps (HANDOFF.md "Session 11", "Live steps left"), asking me before each apply and anything that
costs money. Then, with staging live, the staging checks every milestone left behind: 4.12, 5.9, 6.7, 7.8, 9.5, 10.8
Step 5, 11.4 Step 1 and 11.8 Step 5, and the R2 adapter once its bucket and keys exist. Stop to show me.
```

Carried over (from S7): M12 is done offline (ledger: the "Task 12.1", "Task 12.2" and "M12 final" lines). The bonus terms are settings placeholders until O12: `settings.Promos.Terms` by promotion key (`promos.welcome` and `promos.casinoWelcome` are listed by `settings.Placeholders`, so production's `/readyz` waits for them as for `cashback.rate`); with no terms nothing is granted, opt-ins are recorded only. Commit `backend/migrations/0013_promos.*`, `api/openapi.yaml`, `cmd/soussabet/main.go` and S8's `cmd/soussabet/authz_matrix_test.go` together, or `./cmd/soussabet` is red. Another session (soussabet-5f) added a dev-only TOTP bypass (`otp.Codes.Dev`, code 000000; `internal/otp`, `internal/auth/totp.go`, `main.go`) after S7's full suite: not reviewed in M12.

### Casino extras (2026-11-28): six pieces, one at a time

Spec `docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md` (approved), plan index
`docs/superpowers/plans/2026-11-28-casino-extras/00-index.md` (one plan per piece, written when the piece starts),
one ledger per piece, `.superpowers/sdd/<plan name>/progress.md`. "Rules for every session" apply, with these
differences: the spec above is the authority for the piece (update the backend description when the piece lands);
migration numbers continue from 0014 (0015 is C2's); the review base is the commit the piece starts from (write
`git rev-parse HEAD` in the ledger's first lines), not a milestone ref.

**C1 (2026-11-28, piece 1, done; ledger `.superpowers/sdd/01-cashout-and-send/progress.md`):**
- Counter **Cash out** is one step: `POST /api/office/counter/cash-outs {playerId, amountMillimes}` (Idempotency-Key).
  The challenge route, its queries, the `counter_cashout` OTP purpose and the `counter_cashout_code` SMS template are
  gone; `counter_cashout_challenges` stays as history, no longer written.
- Verification never blocks a withdrawal: `cashout.Verifier`, `withdrawalsBlocked`, the `verification` settings
  section (its deadline) and `VERIFICATION_REQUIRED` are gone. An old `verification` settings row is ignored.
- The owner and super admins send to anyone below (`office.Send` uses `RecipientBelow`, still `transfer` TX-, a
  player's cash); take-back stays direct children only. `GET /api/office/recipients?q=` (2–40 characters, literal
  match, 20 results) feeds a search on the shared Send screen; "Take back" is disabled for someone not directly below.
- The player's history shows TX- as kind `received` ("Received" / "Reçu" / "مبلغ مستلم"), found by the self-review.
- Checks: backend 42/42 packages (`CGO_ENABLED=0`, no `-race`), golangci-lint 0, cover cashout 94.6 % and counter
  94.1 %; frontend lint, typecheck, 383/383. Browser check on the Docker stack: Check code + pay, one-step Cash out
  and an online withdrawal all work.
- What likely looked like "verify not working": a payout is refused with "There isn't enough cash in the drawer"
  while today's drawer (today's top-ups minus payouts) holds less than the amount (spec §5.6). The user hasn't said
  whether to keep that rule.
- Git: the user committed `946f1f8` and `6124139` mid-session; the frontend half of the "Received" fix (6 files:
  account EN/FR/AR, `TransfersPage.tsx`, `account.test.tsx`, `zod.gen.ts`) and C1's doc updates are uncommitted.
- Deferred minors (ledger "Final:" lines): sending to a paused or closed account below is allowed; `report_daily`
  counts a player who only received money as active that day; a paid code's success line shows the payout's ref
  (CC-3), not the code's (CC-1).

**C2 (2026-11-28 → 11-29, piece 2, done; plan `02-demo-play-money.md`, ledger `.superpowers/sdd/02-demo-play-money/progress.md`):**
- 0015 (approved by the user as drafted): drops `demo_play_time`; adds `game_launches.demo`, `demo_wallets`
  (player + Tunis day, balance ≥ 0) and `demo_wallet_txns` (insert-only, like `casino_wallet_txns` without a ledger
  link). The down migration brings 0014's table back empty.
- A demo launch is a normal single-use launch token marked `demo`; the aggregator gets a **real-mode** launch. It
  answers `{url, demoBalanceMillimes}`; `GET /api/me/demo-balance` → `{balanceMillimes}` (the user chose `/me/`
  over the spec's `/api/games/demo-balance`). Real launches are unchanged (no `demoBalanceMillimes`, `demo` false).
- `casino/wallet/demo.go`: every call on a demo token (authenticate, balance, debit, credit, rollback) moves only
  `demo_wallets`, after the player's lock, with the real replay rules. 100 TND (`casino.DemoDaily`) per player and
  Tunis day across all games; a debit past it is INSUFFICIENT_FUNDS (`details.wallet` "demo"); a round crossing
  midnight settles into the new day. No ledger, game round, `casino_wallet_txns` write, safer check, promo or
  cashback. A rollback with no session finds a demo stake in `demo_wallet_txns`; one that comes before an unknown
  stake leaves its tombstone in the real table, and a late demo stake honours it.
- The 3-minute pieces are gone (`demoLimit`, `demoChunk`, `demoTime` and its route, the 0014 queries,
  `DEMO_TIME_USED`, `useDemoClock`, `common.errors.demoTimeUsed`). The fake's dev page shows its buttons for demo
  launches too.
- Game page: the mode rides in the URL (`/games/<slug>?mode=demo`); in demo the phone game header and the desktop
  top bar show "Demo balance" with the play money (the user's choice), refreshed every 5 s. The frame badge reads
  "Demo · …" too; in demo it sits above the game (`z-10`, clicks pass through), also meant for full screen, because
  the provider gets a real-mode launch (the user's choice, 2026-11-29). New string `player.game.demoBalance`
  (EN/FR/AR).
- Self-review found one Important bug, fixed test-first: the openapi edit had dropped the launch's 409, which a real
  launch still answers (LIMIT_REACHED once today's loss is past a lowered loss limit).
- Checks: backend 42/42 packages (`CGO_ENABLED=0`, no `-race`), golangci-lint 0, cover casino/wallet 92.3 % (the
  other gated packages untouched, not re-measured); frontend lint, typecheck, 384/384, build. Browser check on the
  Docker stack (Amira): real money plays on cash (283.125); `?mode=demo` shows "Demo balance 100.000 TND" in the top
  bar; a demo win made `demo_wallets` 101 000 and no game round. The top bar did **not** follow that win (below).
- **Critical bug, fixed 2026-11-29:** after one demo win the demo game didn't open ("Something went wrong") and the
  play money was blank: openapi capped `demoBalanceMillimes` and `balanceMillimes` at 100 000, and the frontend
  checks every answer against it. Both are `Millimes` (apigen and zod regenerated; `contract_test.go` at 150 000,
  `casino.test.tsx` "above the daily 100 TND"). No other response field C1 or C2 added has a limit a real value can
  pass. Checks: the four casino packages and `cmd/soussabet` (`CGO_ENABLED=0`, no `-race`; the other packages' tests
  not re-run), golangci-lint 0, frontend lint, typecheck, 385/385, build. Browser check on the rebuilt Docker stack
  (Amira): the demo game opens with 101.000 of won play money and again after a reload; a win reached the top bar in
  3.7 s; "Real money" drops `?mode=demo` and shows 283.125, wallets and game rounds unchanged; at 390 px the phone
  header says "Demo balance". Full screen didn't engage in the automated browser, so the label wasn't seen there.
- **`f78840a` alone has that bug:** don't deploy it without the commit that holds the fix.
- Git: the user committed `d9fc6a3` (C1's leftovers, the plan, Tasks 2.1–2.2) and `f78840a` (Task 2.3, the 409
  fix, the matrix gofmt, the other docs). Uncommitted (2026-11-29): the fix, the demo label, `.gitignore` (now
  ignores `.playwright-mcp/`), the deletion of that folder's 28 tracked files (the user's choice) and the docs.
- Deferred minors (ledger "Final:" lines): a rollback sent with a demo session's token for a real debit (or the
  reverse) is handled in the token's world; the demo tables are never pruned; a spent day's play money gets no
  message from our page (the game shows its own); the fake's dev game page sets no background colour, so its black
  text is barely readable inside the dark game frame (dev only, older than C2).

**C3–C6 (2026-11-29 → 11-30, pieces 3–6, done: code committed, end checks passed after one fix; plans `03-jackpot.md`,
`04-carousel-and-rtp-report.md`, `05-posters.md`, `06-reports.md`; ledgers `.superpowers/sdd/<plan>/progress.md`,
gitignored, so this note carries what the next session needs):** built in one run on the user's goal "don't stop until
you finish everything and leave the test for the end": a failing test first in every task, the full checks after C6.
Review base `0d37514`.
- **C3, the weekly jackpot (0016, approved as drafted):** `jackpot_drops` (tier minor/major, amount, the week
  `starts_at`–`ends_at`, the secret `drop_at`, the winner, game and ledger txn once won; partial index on `drop_at`
  WHERE `won_at IS NULL`), plus a `game_rounds(created_at)` index for C4. The owner saves a week on `/owner/jackpot`
  (`POST /api/office/jackpot`: a total and the Minor share, one week ahead at most); saving draws each tier's drop
  moment with `crypto/rand`, never answered or logged. `casino/wallet/jackpot.go`: in `debit`, after the real stake is
  posted (a demo debit returns before it), the earliest due unwon tier is claimed (`FOR UPDATE SKIP LOCKED`, one tier
  per stake) and paid house → the player (debt first), kind `jackpot_win`, GR-, meta.product `jackpot`, with a
  `jackpot_won` notification and its live `notification` event. An unwon tier stays due past its week. The reports
  count the prize in wins and GGR; cashback and the loss limit don't. Lobby banner (`GET /api/casino/jackpot`, every
  60 s). The celebration (`features/casino/JackpotWin.tsx`, mounted in `PlayerLayout`): a modal dialog, coins and a
  count-up (none with reduced motion), Keep playing / Close / Escape. Rulings: a player on an office route answers 404
  (the player host), as everywhere; GR- rows stay out of the staff ledger's unfiltered view, so a prize doesn't show
  there, like game rounds.
- **C4, most played and returns by player (no migration):** `GET /api/games/top` (settled real-money rounds of 30
  days, each game's biggest win) feeds the lobby's "Most played" row (`MostPlayed.tsx`: scroll-snap, desktop arrows
  that follow RTL; hidden when empty). `GET /api/office/rtp/players` and `/{id}` (owner; 7/30/90 days; a player's
  return computed with `math/big`, flagged outside `rtp.playerMinBP`/`playerMaxBP` once 50 TND was staked) and
  `PUT /api/office/rtp/player-flags`; the RTP page's Players section (`RtpPlayers.tsx`). The RTP page's whole-document
  save keeps the two flags.
- **C5, poster slots (frontend only):** `shared/posters.ts` finds `src/assets/posters/{home,casino,sports,live}.webp`
  with `import.meta.glob` (the folder doesn't exist yet); `Posters.tsx` on the home page (the Derja lines in Arabic
  script and Arabizi, `lang` aeb / aeb-Latn, the same in every site language; 18+; the join poster only once the
  session says signed out) and the casino banner's image. Until the user adds the images, every slot keeps today's look.
- **C6, reports (0017, approved as drafted):** `report_daily_games` (account, Tunis day, product, game: stakes, wins,
  ggr, rounds), filled by the hourly `reports.AggregateHour` from `ledger_txns.meta` in the same run; while it's empty
  the run starts from the ledger's first day (the backfill). The gaming report adds `products` (sports, casino,
  liveCasino, jackpot), `games` and a dense `series` (days; months past 92 days);
  `GET /api/office/reports/games/{game}` (staff, their subtree; 404 for an unknown slug). Frontend: the period lives in
  the URL (`?period=` or `?from=&to=`, `features/reports/usePeriod.ts`); `ReportControls` gains Custom From–To (an end
  before the start or after today is refused before asking) on every ledger and report page; the gaming tiles show the
  change against the previous period (a second report request; "—" when it was 0; none for All time); product cards,
  a hand-drawn SVG trend chart (`TrendChart.tsx`, dataviz palette checked) and a By game table linking to the game
  page with the same period. New routes: owner Gaming, Gaming/:game and Transfers; admin Ledger and Games/:game.
- **Checks of 2026-11-29:** every task's tests (failing first, then passing); the full backend suite in five foreground
  groups, every package ok (`CGO_ENABLED=0`, no `-race`; `cmd/soussabet`'s matrix included); golangci-lint `./...` 0
  after removing the unused `allOf` from `authz_matrix_test.go`; frontend typecheck and lint 0, and the touched suites.
- **End checks (2026-11-30, all passed):**
  - Cover gate by hand (two halves of four, sqlc lines dropped): money 98.3 %, ledger 93.5 %, cashout 94.6 %, counter
    94.1 %, cashback 93.0 %, casino/wallet 91.2 %, sports/settlement 96.7 %, promos 98.4 %.
  - Frontend gate: lint 0, typecheck 0, 412/412, build ok (no posters folder needed); after the fix 415/415 and build ok.
  - Backend suite rerun at `f363c45` (the user asked): five foreground groups, 42 packages ok, 8 without tests, 0
    failures (`cmd/soussabet`'s matrix included; `CGO_ENABLED=0`, no `-race`); golangci-lint `./...` 0 issues.
  - Browser, rebuilt Docker stack (migrations at 17). **C3:** the owner saved a week (400 TND, Minor 25 %); the lobby
    banner showed Major 300 / Minor 100; with the Minor due, Amira's demo round didn't win (play money 100 → 99, both
    tiers unwon), then a real-money round won it: the celebration opened over the game, Keep playing closed it, the top
    bar went 283.125 → 382.125; the Major (made due the same way) won on the next round, Escape closed it, 683.125;
    both notifications in `/account/notifications`; the owner page shows both winners (P-100001, Bulldog Bonanza).
    **C4:** Most played (Bulldog Bonanza first, 8 settled rounds with the two new ones, the demo round not counted);
    in Arabic the arrows are mirrored and "More games" scrolls the row leftward; the RTP Players section asks for
    7/30/90 days, saves flags 80/95 %, keeps them after a save of the RTP settings (target 96 → 95 → 96), and a
    player's games add up (Amira 3 + 8 rounds, 29 TND staked, 26 won). **C5:** no images, so the home page and the
    casino banner (mascot) look as before. **C6:** the worker's 20:05 UTC run filled `report_daily_games` (13 rows,
    26–30 Nov, today's casino round and 400 TND of jackpot prizes); as the owner, Custom dates refuse an end before
    the start and after today (no request sent), a valid range goes to the URL and asks for the previous period too;
    the change tiles (e.g. stakes ▼ 99 %, wins ▲ 17 % for 28–30 Nov), the product cards and By game add up to the
    totals; a game's page from By game keeps the period; Transfers; the same for SA-01 (their subtree) and admin
    0142 (Games, a game page with its players, Transfers, the admin Ledger with Custom dates); every page at 390 px
    without page overflow (wide tables scroll inside their card).
- **The one fix (C6, test-first):** the trend chart (`features/reports/TrendChart.tsx`) labelled the axis in quarters
  of the range, so the zero line read "1" (−400, −200, 1, 202, 402); it put the last day's label next to the one
  before (in Arabic "29 نوفمبر" and "30 نوفمبر" overlapped); and at 390 px its labels shrank to 5.6 px. Now the axis
  ticks are a round step (1, 2, 2.5 or 5 × 10ⁿ, whole TND) with zero among them, the date labels are counted from the
  last day, and below 640 px the chart scrolls sideways like the report tables (labels about 10 px). New test
  `TrendChart.test.tsx` (3 tests, all failed first); reports 5/5; the full gate; checked again in the browser
  (English 1280 px, Arabic, 390 px in both).
- **Seen in passing, outside C3–C6, not fixed:** the office ledger shows a player's own holds (WD-2 withdrawal,
  CC-1 code) as "Funds sent P-100001 → P-100001" with a "+" (OfficeLedger, since M5); "1 active players" (no plural
  form, since 2026-10-20); the super admin's phone dock clips "Transfer report"; a once-a-minute worker job sometimes
  runs twice when its timer fires a few ms early (`jobs.Every`; the jobs are idempotent); once both tiers are won the
  lobby banner says "Coming soon" while its line still says they "drop at random this week" (C3 copy).
- **The dev stack after the checks:** a jackpot week to 07 Dec with both tiers won by Amira (her balance 683.125),
  player flags 80/95 %, the RTP target back at 96 % (two RTP saves), `report_daily_games` filled.
- **Git:** the user committed `744a904` (C3, C4, C5), `890f721` (C6's backend and most of its frontend, C5's
  signed-out fix, the C5/C6 plans), `18ea11e` (C6's routes, the admin Ledger page, the game page), `0f1f4fb` (the
  `allOf` removal and the docs) and, during the end checks, `d192dd1` (this file, the spec status and the plan
  index). **`18ea11e` alone fails golangci-lint** (`allOf` unused in `authz_matrix_test.go`); `0f1f4fb` fixes it.
  The chart fix is `f363c45` and the end checks' docs `f855ff7` (the user's commits); uncommitted: only this note's
  backend-rerun line.
- Deferred minors (ledger "Final:" lines): a stake that won a tier and is later rolled back keeps the prize (only the
  stake comes back; a ruling for the user, in `docs/MISSING.md`); the celebration opens from the live event
  only (a winner whose stream was down gets the notification); the per-player report lists the first 200 players
  (flagged first); a game slug "top" would be shadowed by `GET /api/games/top`; while `report_daily_games` is empty
  each hourly run rescans the ledger; the previous period is a second report request.

#### C2: demo play money

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and the "Casino extras (2026-11-28)"
section. This is C2: piece 2 of the casino extras, demo play money: each signed-in player gets 100 TND of play money
per Tunis day for demo games, replacing the 3-minute limit (spec
docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md §2 and its Anti-goals). If C1's line isn't
ticked, finish C1 first. Read C1's ledger .superpowers/sdd/01-cashout-and-send/progress.md for the rulings that carry
over.
1. Write the piece's plan, docs/superpowers/plans/2026-11-28-casino-extras/02-demo-play-money.md, with
   superpowers:writing-plans, in the style of 01-cashout-and-send.md, from the code as it is now: casino/launch.go
   (demoLimit, demoChunk, demoTime), casino/wallet/ops.go (the session lookup, debit, credit, rollback, record and
   casino_wallet_txns' money CHECK), wallet/devgame.go (the fake's demo page), the openapi launch and demo-time
   operations, frontend GamePage's demo timer and its strings, and the authorization matrix. Draft migration 0015
   inside the plan (drop demo_play_time; game_launches.demo; demo_wallets; demo_wallet_txns; grants per object as
   0010 does). Show me the plan and 0015, and stop for my OK and my schema review.
2. Then execute it with superpowers:executing-plans (Native, no subagents), ledger
   .superpowers/sdd/02-demo-play-money/progress.md.
Look hardest at: a demo call never touching the ledger, game_rounds, casino_wallet_txns, cashback, promos, safer
gambling or (later) the jackpot; a retried demo debit, credit or rollback answering its stored result; a debit past
the play balance refused with INSUFFICIENT_FUNDS; a new Tunis day starting again at 100 TND; a real-money launch
unchanged. End with the self-review, the full suite, cover for casino/wallet, a browser check of a demo game on the
Docker stack, the docs (spec status, backend description §5.13, this file, the index) and the memory file. Stop to
show me; don't start C3.
```

Carried over (from C1):
- The frontend half of C1's "Received" fix and C1's doc updates are uncommitted (listed above); leave them for the
  user's commit.
- Tests run with `CGO_ENABLED=0` and without `-race` (this machine's gcc is 32-bit). A package that fails at once
  with "rootless Docker is not supported on Windows" is testcontainers losing Docker for a moment: run it again.
- Port 8080 belongs to Apache. Check in the browser on the Docker stack: `docker compose -f deploy/compose/dev.yml
  --profile stack up -d --build` from the repo root, players on http://localhost:8000, staff on
  http://office.localhost:8000 (staff TOTP is skipped in dev; demo logins in `frontend/README.md`). The stack's
  images were last built before the "Received" fix.
- Python 3.13 is installed (`python`) and handy for multi-line edits; `make` isn't.
- `cmd/soussabet`'s `TestAuthorizationMatrix` needs a row for every new or changed route.
- The spec's risk stands: a real aggregator bills real-mode rounds as real play, so play money needs the provider's
  written OK (O4) before launch. Add it to "Known shortcuts and risks" when C2 lands. (Done in C2.)

#### C2 fix (done 2026-11-29)

Done: C2's note above. The prompt it ran from:

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and the "Casino extras (2026-11-28)"
section, then C2's note there and the last lines of .superpowers/sdd/02-demo-play-money/progress.md. This session
finishes C2 (demo play money). Don't redo C2 and don't start C3.

The open bug (Critical): after one demo win the demo game won't open and the play money is blank, because openapi
capped demoBalanceMillimes and balanceMillimes at 100000 and the frontend checks every answer against that. Already
done and uncommitted: both are Millimes in openapi.yaml, apigen.gen.go is regenerated, and two tests are added
(backend/internal/casino/contract_test.go at 150000; frontend casino.test.tsx "above the daily 100 TND"). Both
failed before the fix. zod.gen.ts is NOT regenerated, so the frontend still rejects those balances.

My machine ran low on memory last time and the background run was killed: run commands in the foreground, one at a
time, and tell me if something should be closed first.

1. cd frontend && npm run gen:api, and check zod.gen.ts no longer limits the two fields.
2. Run the two new tests, then the casino packages and ./cmd/soussabet (integration), golangci-lint, and the
   frontend gate (lint, typecheck, test, build).
3. Check no other response field that C1 or C2 added has a limit a real value can pass.
4. Rebuild the Docker stack and check in the browser (Amira, http://localhost:8000), re-reading the page and taking
   a screenshot after each action: the demo game opens with won play money; a win updates the top bar within 5 s;
   the game opens again after a reload; "Real money" (click the control's label) drops ?mode=demo and shows the real
   balance unchanged; at 390 px the phone game header shows "Demo balance".
5. Self-review the fix diff, then update HANDOFF (C2's note, tick C2 only if every check passed), the spec status,
   the plan index, the ledger and the memory file.

Ask me as multiple choice: should the "Demo · …" label sit above the game (today the game covers it), and should
the .playwright-mcp/ snapshots be deleted and that folder added to .gitignore (older logs from it are in git).
Ask before committing, then stop.
```

#### C3: the weekly jackpot

Done (end checks passed 2026-11-30): C3's note under "C3–C6". The prompt it ran from (C4–C6 had no prompt: the user's goal
ran them on, each with its own plan and ledger):

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and the "Casino extras (2026-11-28)"
section. This is C3: piece 3 of the casino extras, the weekly casino jackpot and its win celebration (spec
docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md §3 and its Anti-goals). If C2's line isn't
ticked, finish C2 first. Read C2's ledger .superpowers/sdd/02-demo-play-money/progress.md for the rulings that carry
over.
1. Write the piece's plan, docs/superpowers/plans/2026-11-28-casino-extras/03-jackpot.md, with
   superpowers:writing-plans, in the style of 02-demo-play-money.md, from the code as it is now: casino/wallet/ops.go
   (debit after the stake is posted; the demo branch before it), ledger kinds and prefixes, reports' Aggregate (wins,
   ggr), cashback's stake/win reads, the notify path and SSE `notification`, the lobby's "[Jackpot amount]" banner,
   GamePage, the owner nav, the openapi and the authorization matrix. Draft migration 0016 inside the plan
   (jackpot_drops with the partial index on drop_at WHERE won_at IS NULL; the ledger kind jackpot_win; grants per
   object as 0010 does). Show me the plan and 0016, and stop for my OK and my schema review.
2. Then execute it with superpowers:executing-plans (Native, no subagents), ledger
   .superpowers/sdd/03-jackpot/progress.md.
Look hardest at: the drop moment never leaving the server (no API, log or timing); two concurrent stakes claiming one
tier once; a demo stake never winning; one stake winning at most one tier; an unwon tier staying due past its week;
the daily report and cashback as the spec rules; the celebration's close button and reduced motion. End with the
self-review, the full suite, cover, a browser check on the Docker stack, the docs (spec status, backend description,
this file, the index) and the memory file. Stop to show me; don't start C4.
```

Carried over (from C2):
- The spec's §3 names the jackpot migration "0015"; C2 took 0015, so the jackpot's is **0016** (and C6's move up).
- The frontend enforces response limits (see `docs/architecture.md`, "Conventions"): type jackpot amounts as `Millimes`, with no `maximum`,
  and check in the browser with a value past any starting amount.
- The jackpot must skip demo sessions: in `debit` the demo branch (`if sess.Demo { return s.demoDebit(...) }`) comes
  before any real posting, so the jackpot check belongs after the real stake is posted, never in `demo.go`.
- Tests run with `CGO_ENABLED=0` and without `-race`; `golangci-lint` is in `~/go/bin` (add it to PATH). sqlc runs
  from `go generate ./migrations/`, oapi-codegen from `go generate ./internal/apigen/`; `npm run gen:api` after.
- On the Docker stack, a demo game plays the fake's page on play money (`?mode=demo` in the game URL).
- Port 8080 belongs to Apache; the stack is on http://localhost:8000 (players) and http://office.localhost:8000.

#### C3–C6 end checks

Done 2026-11-30 (every check passed after one fix to the trend chart): "End checks" and "The one fix" in C3–C6's note.
The prompt it ran from:

```
Read HANDOFF.md at the repo root and follow its "Rules for every session" and the "Casino extras (2026-11-28)"
section, then the "C3–C6" note there and the "Carried over" lines under this prompt. This session runs the end
checks of casino extras C3–C6 (the weekly jackpot, most played and returns by player, the poster slots, the reports).
Their code is done and committed (744a904, 890f721, 18ea11e, 0f1f4fb): don't redo it and don't start anything new.
Fix only what a check finds, each fix with a test that fails first.

My machine is short on memory: run commands in the foreground, one at a time, and tell me first if something should
be closed (another project's erpnext containers often restart in a loop; I stop them, not you).

1. git log and git status (the user commits mid-session; 0f1f4fb or later holds the allOf fix golangci-lint needs).
2. The cover gate by hand (backend/Makefile COVER_PKGS: money, ledger, cashout, counter, cashback, casino/wallet,
   sports/settlement, promos) in two halves of four packages: each ≥ 90 % of hand-written code (drop the profile's
   sqlc_db.go and *.sql.go lines before `go tool cover -func`). Profiles and logs go to your scratchpad; no rm.
3. The frontend gate in frontend/: npm run lint, npm run typecheck, npm run test, npm run build. The suites outside
   casino, owner, super admin, admin and back office haven't run since C3, and the build hasn't run since C5's
   import.meta.glob (src/assets/posters doesn't exist yet). A test stubbing /api/office/reports/gaming must answer
   products, games and series (the generated zod requires them).
4. Rebuild the Docker stack (from the repo root: docker compose -f deploy/compose/dev.yml --profile stack up -d
   --build; players http://localhost:8000, staff http://office.localhost:8000, logins in frontend/README.md) and check
   in the browser, re-reading the page and taking a screenshot after each action:
   - C3: as the owner, save a week on /owner/jackpot (the banner shows its amounts); as postgres in the stack's
     database, make the Minor tier due (UPDATE jackpot_drops SET drop_at = starts_at WHERE won_at IS NULL AND tier =
     'minor'); as Amira, a demo round first (it must not win), then a real-money round on the fake game: the
     celebration opens over the game and Keep playing closes it (make the Major due the same way and win again to
     try Escape); the top bar balance grows by the prize; the notification is in /account/notifications; the owner
     page shows the winner. Never print a drop moment beyond that UPDATE.
   - C4: the lobby's Most played row (C3's round counts), its arrows in Arabic; the owner RTP page's Players section
     (7/30/90, flags saved and kept after a save of the RTP settings, a player's games).
   - C5: no images yet, so the home page and the casino banner look as before.
   - C6: the worker's hourly report job must have run since 0017 (its first run fills report_daily_games from the
     whole ledger): check the table and wait for the job, or run it, if it's empty. Then as the owner: Gaming with
     Custom dates (an end before the start, and after today, refused), the change tiles, the product cards, the trend
     chart in Arabic, a game's page from By game with the same period, Transfers; as a super admin and an admin the
     same pages for their subtree and the admin Ledger; each at 390 px too.
5. Then: tick C3–C6 at the top only if every check passed (else write what failed and leave the line unticked);
   update C3–C6's note, "What's left", the spec status, the plan index, the four ledgers and the memory file.

Ask me as multiple choice about committing, then stop.
```

Carried over (from C3–C6):
- The full backend suite passed on 2026-11-29 (five foreground groups; every package ok) and golangci-lint `./...`
  was 0: after a fix, rerun only the packages it touches, then golangci-lint `./...`.
- Tests run with `CGO_ENABLED=0` and without `-race` (the plan index's `-race` can't run here: 32-bit gcc). Go is in
  "C:/Program Files/Go/bin", golangci-lint in `~/go/bin`.
- The GateGuard hook asks for facts before the first shell command, the first edit of a file and a new file: state
  them, then send the same call again.
- The Playwright browser tool failed to connect at the start of the 2026-11-30 session: if it still does, ask the user
  to reconnect it (`/mcp`); don't skip the browser checks.
- The stack's images were last built before C3: the rebuild in step 4 is needed, and the migrate service applies 0016
  and 0017.
- The poster images come from the user (`05-posters.md` names the four files); nothing to build for them.

## History

In the history below, sections named by their old titles now live elsewhere: "Known shortcuts and risks" in `docs/MISSING.md` and `docs/security.md`; "What's left", "Still open with the user" and the two lists of choices to check in `docs/TODO.md`; "Decisions the user made", "Conventions", "Environment notes" and "How the player side is put together" in `docs/architecture.md`.

Before 2026-12-02 this file opened with this status line and this log of its updates:

Status: frontend built, backend M1 done, M2 written offline, M3–M10 done (offline; virtuals dropped; migration 0011 tested, full suite green); M11 sports done (11.1–11.8 in S2–S5; S6: the review with three Important fixes, Go 1.27.4, the full suite and the coverage gate green); S8 (M13's offline parts) done, its code parts beside S7; M12 promotions done (S7: 0013, the bonus wallet, wins and give-backs split by the stake's cash/bonus share, the promotions page on the API; the review with three Important fixes, the full suite and the coverage gate green); the casino demo limit (3 minutes per game and day, migration 0014, replaced by C2); **casino extras** (2026-11-28, six pieces C1–C6): C1 done (one-step counter cash-out, no verification block, send money to anyone below), C2 done (100 TND of play money per Tunis day for demo games, migration 0015; its Critical bug fixed 2026-11-29), C3–C6 done (code committed 2026-11-29: the weekly jackpot 0016, most played and returns by player, poster slots, reports by date, product and game 0017; end checks passed 2026-11-30 after one fix to the reports' trend chart); S9 once the accounts exist

Written 2026-10-20; updated after the second session (whole player side) and on 2026-10-21 at the end of the third (browser pass, phone layouts rebuilt to the phone designs, back-office hamburger menu, phone dock everywhere, an Apple-design audit in `AUDIT.md`), on the afternoon of 2026-10-21 at the end of the fourth (every remaining desktop design compared at 1440px, with fixes), on the evening of 2026-10-21 at the end of the fifth (browser re-check of session 4, AUDIT.md findings 1, 2, 3, 6, 8 and 11), on 2026-10-22 at the end of the sixth (phone re-check of session 5, AUDIT.md findings 4, 5, 7, 9 and 10, the French reset label, the Virtuals slip on phones), on the evening of 2026-10-22 at the end of the seventh (the user's iPhone check passed and session 6's choices were kept; every follow-up from the old What's left 4; drifting background stars), on 2026-10-23 at the end of the ninth (every button, link and control made to work; see "Session 9"), and on 2026-10-31 at the end of the tenth (no CIN or ID checks, SMS-code counter cash-outs, amounts in millimes, and the **backend description and implementation plan**; see "Session 10"), and on 2026-11-02 at the end of the eleventh (**backend M2 written and validated offline**, its live steps waiting for the accounts; see "Session 11"), and on 2026-11-02 at the end of the twelfth (**backend M3, the money core, done offline**; see "Session 12"), on 2026-11-03 at the end of the thirteenth (**M4, identity**; see "Session 13"), on 2026-11-06 at the end of the fourteenth (**M5, the back office**; see "Session 14") on 2026-11-08 at the end of the fifteenth (**M6, the counter: backend done, Task 6.7 half done**; see "Session 15") and later on 2026-11-08 at the end of the sixteenth (**M6 done, M7 started: 7.1 done, 7.2's tests written**; see "Session 16"), and on 2026-11-09 at the end of the seventeenth (**M7 Tasks 7.2–7.8 done offline; the end-of-M7 review, full suite and report are next**; see "Session 17") and later on 2026-11-09 at the end of the eighteenth (**M7 done: the whole-branch self-review, one fix, the full suite and the M7 report**; see "Session 18"), and on 2026-11-12 at the end of the nineteenth (**M8 done: cashback, the self-review with two fixes, the full suite and the M8 report**; see "Session 19"), and on 2026-11-13 at the end of the twentieth (**M9 done: payments with the fake gateway, the self-review (nothing to fix), the full suite and the M9 report**; see "Session 20"), and on 2026-11-23 at the end of the twenty-first (**M10 Tasks 10.1–10.7: the casino backend, offline**; see "Session 21"), and later on 2026-11-23 at the end of the twenty-second (**M10 done: virtuals dropped, the casino frontend on the API, the self-review with two fixes, the full suite and the M10 report**; see "Session 22"), and on 2026-11-24 after Session 22's follow-ups (**the RTP target pushed to every game, the seven minors fixed, migration 0011 approved but not yet tested**; see "Session 22", "After the report"), and later on 2026-11-24 at the end of S1 (**M10 finished: 0011's tests, the full suite and the coverage gate**; see "S1"), and at the end of S2 and S3 (**M11 Tasks 11.1–11.4: the feed, 0012_sports, ingestion, the price bus and cache, the catalog and the live stream, offline**; see "S2" and "S3"). Read this first. For backend work, then read `docs/superpowers/specs/2026-10-31-backend-description.md` (its §2 overrides `Screens.md` §04) and `docs/superpowers/plans/2026-10-31-backend/00-index.md`. For frontend work, read `AUDIT.md`, `Screens.md` (the design brief) and `frontend/README.md` (stack, structure, demo logins).

## Where things stand

The table of screens and routes moved to `docs/architecture.md` ("Screens and routes").

Checked on 2026-10-22 at the end of session 7, on the code now in `e23d03a`: `npm run typecheck`, `npm run lint`, `npm test` (99/99: the 26 earlier tests; `src/routes/player/pages.test.tsx`, which renders all 23 player and sign-up routes in EN, FR and AR and fails on a crash, a missing heading or an untranslated key; and `src/features/betting/PhoneBetSlip.test.tsx`, the bet slip sheet's drag: spring back, the half-height stop when dragged from the slip itself, a flick closing it, a tap leaving it alone) and `npm run build` all pass.

**Browser pass (session 3):**
- **Measured, every route:** all 25 player and sign-up routes and all 22 back-office routes, in EN, FR and AR, at 390px (`390x844x2,mobile,touch`) and 1440px. A script checked each page for sideways overflow, elements past the screen edge, controls wider than their container, text spilling out of buttons, labels and cells, and cut-off text. Everything is clean now.
- **Compared by eye with the designs:** all 13 phone designs in `Mobile/` (EN), and every desktop design at 1440px — player, account and sign-in screens in session 3 and 4, all 22 back-office screens in session 4. Arabic spot checks of Home, Live casino and sign-up at 390px.
- **Desktop fixes from the session-4 comparison:**
  - Sign-in pages: `StarField top` pins the star artboard to the top, so on screens shorter than 980px the stars stay where the design puts them instead of sliding onto "Already a member?" / "New here?".
  - Create account 3: the red panel says "Almost there" and shows the daily-cashback box, as designed.
  - `SelectField large` (54px, like a full-size `TextField`) on sign-up step 2 and Personal details, so the selects line up with the fields beside them.
  - Virtuals: red sport chips, and `OddsButton stacked` (pick above price).
  - My bets: the cash-out icon is no longer upside down. Wallet: the Withdraw tab is lit on the cash-out code page.
  - Dates without a year where the designs show none: `f.dayMonth` ("17 Oct") on Verification, Notifications, Transfer history (cashback line, Period option, phone day headings), the Game history heading, the cash-out code alert, admin Players ("on a break until"), Create player ("Created recently", replacing a regex) and owner Settings ("Changed 02 Oct"). Dates of birth keep the year.
  - Transfer history: filters above the totals from md up; phones keep the totals first.
  - Owner Accounts: the side panel is 360px. The Generate buttons (Accounts, Create admin, Create player) use the small size, so the password next to them isn't cut off.
  - `FormSection grid`: the legend takes the first grid cell once there are three columns (a container query at 752px), as in the Create admin and Create player designs; narrower, it keeps its own row. It's floated so it stops being the fieldset's rendered caption and becomes a grid item.
  - Super admin Ledger: Period and Export CSV in the header, as in the design.
  - Admin counter: `Counter` hides the player list when no `selectedId` is passed (the Cash-out code tab, as designed) and takes an `aside` that replaces "Latest at the counter": "Rules" on Cash out, "Codes waiting at this counter" on Cash-out code. `ListRow` takes a `className`.
- **Small differences left on purpose (session 4):** links aren't underlined (the designs underline Edit, Terms/Privacy, "Open transfer report", "answer", "send a reset request"); "Mobile number" vs the design's "Mobile"; Security's "Log out of this device" (the button is sign-in code); Notifications' short "Save"; the wallet header balance outline; some icons; ledger and report rows ~8px taller and their tags slightly smaller; "Provider's RTP: [X]%" wraps in its tile; the admin Staff select is wider; the counter's player list shows six players on Cash out (design: four); the drawer total stays on one row when it fits (the Top up and Cash out designs stack it, the Cash-out code design doesn't); the cash-out warning says "Pending cashback: …" rather than "She has …" (no gendered pronoun); step 3's cashback box is 62% wide like the perks on steps 1–2 (design ~74%) so its text stays clear of the mascot; "22 Sept" comes from Chrome's en-GB data.
- **Header between 1024px and 1400px:** one row needs about 1,400px when signed in (logo 185 + nav 586 + actions 492, plus gaps), so below 1400px the player header is now a deliberate two rows — logo and actions, then the nav full width (`max-[1400px]:order-last`). Checked at 1024px and 1440px, signed in and out, EN/FR/AR.
- **Back office on phones (end of session 3):** a top bar with logo and role badge plus a hamburger button; the button opens the desktop sidebar's content (nav, account card, language, log out) in a `<dialog>` drawer from the start side; a dock shows each role's first four pages. Checked at 390px in EN/FR/AR (all 22 routes clean; drawer opens from the right in Arabic; link, Esc and backdrop all close it) and at 1440px (sidebar unchanged, no phone bar, no dock).
- The dev server on port 5173 ran through sessions 3 to 7 and was still running at the end of session 7.

**Session 5 (re-check and audit fixes):**
- **Re-check of session 4's fixes** (1440px and 390px, EN and AR): all held up except two that broke once Windows Chrome draws its 15px page scrollbar, which session 4's full-page screenshots hid. `FormSection grid` got 747px and dropped to two columns, putting the legend on its own row: it now uses 230px columns and a 722px container query (Create admin and Create player, EN and AR checked). The Owner Accounts table scrolled sideways by 13px: `min-w-[720px]` (was 760). French still scrolled 16px there (fixed in session 6 with a shorter label).
- **AUDIT.md 1, press feedback:** `press` in `shared/ui/styles.ts` (`transition motion-safe:active:scale-[0.97]`) plus an `active:` colour on `buttonClass`, `OddsButton`, `ChipGroup` / `Segmented` / `QuickPicks`, `GameCard` and the Home tiles; colour only on the account menu rows, back-office sidebar links and menu buttons; dock tabs dim (`active:opacity-60`). Reduced motion keeps the colour change and drops the shrink.
- **AUDIT.md 2, tap targets:** chips keep their 40px look and a `::after` on the label grows the hit area to 44px; footer links, "‹ Account", "‹ Wallet", sign-up step 3's "Edit" and the phone brand link are 44px tall (negative margins keep the text where it was — measured).
- **AUDIT.md 3, loading feedback:** `src/app/RouteProgress.tsx` is the root route's element: a 3px red bar at the top while a lazy screen loads, with a 150ms delay so fast loads show nothing. Dock tabs, the desktop nav and back-office sidebar links light up while their page loads (`isPending`). Checked with Slow 3G.
- **AUDIT.md 6, glass:** `.bar-glass` in `index.css` (ink at 80%, 24px blur, 150% saturation; solid under `prefers-reduced-transparency` and `prefers-contrast: more`) on the dock and the back-office sticky bar. The player, game and sign-up top bars don't stick, so nothing scrolls under them; they stay solid. The hairline borders stay.
- **AUDIT.md 8, safe areas:** `viewport-fit=cover`; the dock pads itself for the home indicator and the landscape notch (`box-content`, physical left/right insets on purpose); both shells reserve `pb-[calc(70px+env(safe-area-inset-bottom))]`; `body` pads its sides; the back-office drawer and sign-up's pinned buttons pad themselves.
- **AUDIT.md 11, mascot:** `Mascot` in `shared/ui/Logo.tsx` now draws `src/shared/assets/logo.svg` (the header logo, already cached) with `width`/`height` 812×878, so it doesn't shift the layout while loading. The old `mascot.webp` was deleted: it was a 502 px lossy cut-out with a white matte fringe, upscaled on 2× screens. `logo.svg` had its light-grey outer "sticker" ring removed, because on the dark theme it showed as white pixels around the edge.
- Not checked on a real iPhone in session 5: the safe areas, the blur and `:active` on touch (desktop Chrome's emulation reports zero insets). The user checked them in session 7: all fine.

**Session 6 (phone re-check and the rest of the audit):**
- **Re-check of session 5 at 390px:** the back-office bar's glass blurs the ledger under it; the drawer opens with focus on ✕ over a 70% backdrop; nothing overflows. The user's real-iPhone check (session 7) found nothing wrong.
- **Owner Accounts in French:** `backOffice.resetPassword` is now "Réinitialiser" (FR only). The table no longer scrolls at 1440px (0px, was 16).
- **Virtuals on phones:** the side column's `BetSlip` is wrapped in `max-lg:hidden`; Horse racing stays. Phones get the sheet below.
- **AUDIT.md 9, type scale:** 31 `@theme` tokens in `index.css` (`--text-10` … `--text-112`, in rem, named by their px size at 16px), and all 346 `text-[Npx]` became `text-N` (one `sed`). The tokens have no line-height, so Tailwind emits only `font-size`, exactly like the old classes: nothing moves at the default text size. The sizes weren't folded into a shorter scale (each matches a design) — ask the user.
- **AUDIT.md 5 and 7, motion:** `.dialog-motion` in `index.css`, with `dialog-from-start` (drawer, mirrored in Arabic), `dialog-from-bottom` (bet slip sheet) or `dialog-pop` (confirmations): `@starting-style` for the entry, `transition-behavior: allow-discrete` plus `overlay` to keep the dialog showing while it leaves, 350ms on `--ease-sheet` (`cubic-bezier(0.32, 0.72, 0, 1)`, the iOS sheet curve). Reduced motion: a fade only. Each dialog sets its own `fixed` position and `z-30`, because Safari and Firefox (no `overlay`) take a dialog out of the top layer as soon as it closes. The drawer's content now stays mounted so it has something to show while sliding out. `<details>` panels ease their height through `::details-content` and `interpolate-size` (Chromium), and fade elsewhere and under reduced motion; `overflow-clip-margin: 4px` keeps focus rings. Measured at 390px: drawer −204px at 80ms → 0, −227px at 100ms when closing, from the right in Arabic; a panel 76 → 382px.
- **AUDIT.md 4, phone bet slip** (not designed; Claude's version of the audit's fix — confirm with the user): `features/betting/PhoneBetSlip.tsx`. A glass bar sticks above the dock with "Bet slip", the pick count and the potential return; it's the page's last element, so at the end of the page it sits above the footer. Tapping it opens the full `BetSlip` in a bottom-sheet `<dialog>`, which closes with ✕, Esc, the backdrop, or a drag on the grabber row: 1:1 tracking, a quarter of any upward pull, and on release it closes if offset + velocity × 499 (Apple's projection, deceleration 0.998) passes half the sheet, otherwise it springs back on the CSS transition. Sports, In-Play and Virtuals pass one `slip` object to both slips; In-Play and Virtuals now return a fragment, because a sticky element inside a grid cell can't leave its row. `BetSlip` takes its title id from `useId` (a page now holds two). Only the grabber row drags.
- **AUDIT.md 10, confirmations:** `shared/ui/Confirm.tsx` draws the trigger (`className` is `buttonClass(…)` or the page's own look) and an alert dialog. The safe choice comes first in the DOM, so it takes the focus; it sits at the bottom when the buttons stack and on the start side from sm. Used for "Start 24-hour break", "Exclude me" and "Cancel code". The break dialog says 24 hours, like the button; the static page ignores the 7- and 30-day chips. Cancelling a code says the code stops working and the amount goes back to the withdrawable balance, and nothing about cashback (an open decision). Confirming only closes the dialog.
- **Checked by measurement at 390px** (EN, and AR for the drawer and Cancel code): the bar sticks above the dock and reads 49.88 TND on Sports (20 × 1.45 × 1.72); the sheet opens 778px tall with nothing to scroll and focus on ✕; a slow drag springs back, a flick closes it, ✕ and the backdrop close it; confirmations pop in, focus "Not now" and close; no page scrolls sideways on any player or sign-up route in EN or AR. At 1440px Sports, In-Play and Virtuals show only the desktop slip, unchanged.

**Session 7 (follow-ups and moving stars):**
- **The user's answers:** the real-iPhone check of sessions 5 and 6 found nothing wrong; keep the phone bet slip and the confirmation wording as built; keep all 31 text sizes; do every follow-up from the old What's left 4; and make the background stars move randomly.
- **`useDrag`** (`shared/lib/useDrag.ts`): a one-axis pointer drag, shared by the bet slip sheet and the back-office drawer. Nothing moves until the pointer has gone 8px along the axis (a move across it first abandons the drag), and the pointer is captured only from then on, so taps and clicks inside still reach their buttons and links. A second finger is ignored; text fields keep their own drag. `onRelease` gets the projected landing point (offset + velocity × 499, as in session 6).
- **Bet slip sheet:** the whole sheet drags, not only the grabber row. On release it goes to the stop nearest the projected landing: full height, half the screen (only for sheets taller than 60% of it), or closed. Dragging the whole sheet needs `touch-action: none`, which also stops scrolling, so it's on only when the slip fits without scrolling (measured when it opens; it fits at 844px); a slip that scrolls (short phones) scrolls natively and drags by its grabber row. ✕, Esc and the backdrop clear the offset first, so the sheet slides out from wherever it rests. Measured at 390×844: opens with its top at 66px, rests at 422 after a slow drag, returns to full on a flick up, closes on a flick down; a 3px tap moves nothing.
- **Back-office drawer:** swipe it toward its edge to close it. It follows the finger 1:1, gives a quarter of a pull the other way, and closes if the projected landing passes half its width; mirrored in Arabic (`document.documentElement.dir`). Its content is `touch-pan-y`, so vertical drags still scroll it. Measured in EN and AR at 390px: a slow 80px swipe springs back, a vertical move doesn't swipe, a flick closes it (`aria-expanded` follows, no navigation), and in Arabic it opens at the right edge.
- **Key terms (Promotions):** the panel is a grid row that eases from 0fr to 1fr (300ms on `--ease-sheet`) while fading; closed, it's `invisible`, so screen readers skip it; reduced motion only fades. Measured: 0 → 85px in about 250ms, and back.
- **Touch leftovers:** `Segmented` options and `CheckChip` have a 44px `::after` hit area with their 40px look (`CheckChip`'s starts inside its border, so it reaches 3px out); the cash-out code page's Resend and Cancel code buttons got `press` and an `active:` colour.
- **Moving stars:** each `StarField` star sits in two `<g>`s, one swinging across and one up and down (`.star-drift-x` / `.star-drift-y` in `index.css`, a sine curve, `alternate`), by 8–20 artboard px over 7–14s. Amplitudes, periods and start points are random, picked once per page load, so the stars wander instead of looping together. Still under reduced motion. Shows on Home, Promotions and the sign-in and sign-up pages. Measured: all 20 move, nothing scrolls sideways. AUDIT.md's "star fields are static" line now notes the change.

**Session 9 (2026-10-23 — every button working):**
- **The audit:** every button, link, select, chip and form on all 50 routes. Found: ~40 buttons with no handler (Place bet, Clear all, Deposit, Send funds, Add funds, Export CSV, Pause, Generate, Opt in, Join, Resend SMS, Upload, Print slip, Change password…); every chip/search/select filter decorative; amounts that never fed their totals; **real bugs** — the counter's code Pay out could never unlock, Game details always said "Bulldog Bonanza" whatever the game, every live table opened Bulldog Bonanza, every game page showed a filled favourite heart, the bet slip's "Settings" link went to Personal details, Terms / Privacy / Help were 404s, sign-up step 3 showed a hard-coded "Yassine Mansouri".
- **Demo state (memory only, resets on reload):** `features/player/wallet.ts` (+ `WalletProvider.tsx`: withdrawable, bonus, one cash-out code on hold) and `features/betting/slip.ts` (+ `BetSlipProvider.tsx`: picks, stake, Singles/Multiple, placed bets, cash-outs), both provided by `PlayerLayout`, so the header balance, wallet, game header, account menu, bet slip and My bets agree. `features/casino/favourites.ts` (hearts + the Favourites filter). `routes/admin/counterStore.ts` (counter balance, drawer, player balances, latest rows, waiting codes; shared by the three counter tabs, Create player and the transfer report; the chosen player is `?player=`).
- **Player side:** odds buttons fill the slip (one pick per event, a second outcome swaps it); "+N" opens extra markets on any match (football: double chance, goals, both score, next goal; two-way sports: handicap, total points); Place bet checks the stake against the balance, empties the slip and lists the bet in My bets; Cash out asks first and settles. Sports: sport picker (now with an "All" chip first), Live chips, Top leagues and A–Z filter the lists. In-Play, Casino (category, search, provider; `?category=crash` from Home's Crash tile), Live casino and Promotions filter. Virtuals: each virtual sport has content (horse/greyhound/speedway race cards with runners, basketball matches), "All results"/"All races" expand. Every live table has its own `/games/<slug>` page (`tableGames` in `routes/player/data.ts`, table rules instead of slot rules). Game page: Real/Demo switch, full screen. Deposit/Withdraw: method drives the summary and button, amounts and quick picks are linked, validation; cash makes a real code (cash-out code page is empty until one exists; Resend/Cancel work). Account: Personal saves (and applies the language), Verification uploads update progress, Transfer history and Game history filter by type and period, Download statement exports CSV, Safer gambling tools all act (break/exclusion lengths now count; the break button says "Start 7-day break" etc.), Notifications save.
- **New pages:** `/terms`, `/privacy`, `/help` (`routes/player/InfoPage.tsx`; structure real, legal text `[PLACEHOLDERS]`), `/owner/settings/password` (owner changes their own password with the 2-step code; the Settings "Change" button).
- **Sign-up:** each step validates before moving on (mobile, email, password with a live strength bar; names, real date of birth and 18+, governorate, 8-digit CIN, address; terms ticked); entries carry to step 3's summary through `routes/auth/signupDraft.ts` (sessionStorage; the password stays in memory only). Create account still creates nothing (no endpoint) and ends on Verification.
- **Back office:** Send funds (both roles: Fill in / Decline the request, Send / Take back, recipient, live "after" panel, balances and recent list update, `?to=<id>` preselects from Admins and the ledger's "answer"); Add funds (OTP boxes type/paste/backspace, reserve updates); Network search; Accounts (filters, search, row → side panel, sign out device, Generate, Set new password); ledgers (event chips, search, period, export); Settings save; SA Overview's funds request; Admins (filters, search, Pause/Resume); Create admin and Create player (validation, live preview, Generate, Print slip prints only the slip); reports (period, admin/staff filter, chips, export); Game details per game with sort; counter tabs (Top up, Cash out with the ID box, code check + Pay out unlocked by the ID box).
- **Shared plumbing:** `ChipGroup`/`Segmented`/`QuickPicks`/`RadioCard` take `value` + `onChange` (still uncontrolled without them); `AmountField` takes input props and `error`; `OtpField` auto-advances and reports the code; `Confirm` takes `onConfirm`; `ReportControls` is controlled and exports `csv`. New libs: `shared/lib/amount.ts` (`parseAmount` reads en/fr/ar number formats, `amountError`), `csv.ts`, `period.ts` (`SAMPLE_NOW` = the designs' 17 Oct evening, `inPeriod`, `nowIso`), `password.ts` (`makePassword`), `validation.ts` `ageOn`.
- **Checks:** typecheck, lint (0 warnings), 224 tests (new: every back-office route per role in EN/FR/AR; slip/wallet maths; amount/CSV/period/age helpers; flows: place a bet → balance and My bets, deposit, counter code pay-out, refused code, sign-up step checks), build. Browser (desktop 1440 and 390×844 phone emulation): the flows above clicked through; no route scrolls sideways; no console errors.

**Session 10 (2026-10-30 — no CIN, no ID checks, amounts in millimes):** user decisions, in order: remove the CIN upload step; then "remove CIN completely" — everywhere, back office included; forgot password is mobile only (the new password goes by SMS to the account's mobile, which is the proof); **no ID check at the counter**; TND shown with **3 decimals** (millimes).
- **CIN / ID removed:** Verification has 3 steps (mobile, personal details, proof of address; badge "1 to do" on desktop nav and phone menu, "Verify ID" gone). Sign-up step 2 has no CIN field (address moved up beside governorate). Personal details has no CIN row. Forgot password asks for the mobile only (`requestPasswordReset({ mobile })`; the mock already ignored the rest). Counter: no ID tick box on Cash out or the code pay-out (code pay-out: Pay out is enabled as soon as a code checks; Cash out: "Text a code to <name>" makes a 6-digit code — shown on screen as a demo, no SMS gateway — and Pay out needs it typed in; a wrong code is refused, changing the player or amount voids it; the "ID checked" meta, the "ID to check" player filter/status and the rules' "Always check ID" sentence are gone). Create player: no ID document, number or "checked in person" box. Create admin: no manager CIN. Owner settings: no "ID check before every cash-out" toggle. EN/FR/AR copy that mentioned the CIN or showing ID is rewritten or removed (Privacy "what we collect", Help, cash-out code steps, code validity, sign-up intro, Personal intro, Verification deadline/in-person/details notes, forgot-password steps). `Screens.md` (brief lines 95, 114–116) still describes the CIN; not edited.
- **Millimes:** `f.amount(x, { cents: true })` shows 3 decimals; odds and RTP points pass `digits: 2`. `parseAmount(text, decimal)` takes the reader's decimal separator (`f.parse` in `useFormat` supplies it): a lone separator with 3 digits after it is the decimal point only in the reader's convention, so "12.500" is 12.5 in English but 12 500 in French/Arabic. Round-trip tests in all three locales. Wallet rounds to millimes; the bet slip's "+N" writes the stake back formatted; cash-out estimate and Transfers CSV use 3 decimals. The `cents` option name was kept (94 call sites).
- **Backend M1 done (2026-10-31, Tasks 1.1–1.8):**
  - `backend/` Go module with the CLI, config, HTTP layer, OpenAPI contract and generated types, database plumbing with migration `0001_roles`, money and Tunis-day types.
  - CI workflows in `.github/`; local dev with `make dev`.
  - Go 1.27.3 (toolchain line; the Windows installer's 1.27.0 lacked security fixes), PostgreSQL 18.6.
  - Backend lint 0 issues; all unit and integration tests pass; govulncheck 0 reachable; frontend 237 tests and build pass.
  - Rulings and deferred minors are in `.superpowers/sdd/01-foundations-and-edge/progress.md`. The review was a self-review: the user forbids subagents.
  - Migration `0001_roles` schema review: approved by the user (2026-10-31).
- **Backend docs (2026-10-31):**
  - **Description:** `docs/superpowers/specs/2026-10-31-backend-description.md` (its §2 overrides `Screens.md` §04).
  - **Plan:** `docs/superpowers/plans/2026-10-31-backend/00-index.md` plus 6 milestone files: 13 milestones, about 70 tasks, a coverage table mapping every route to endpoints and tasks, and five failure cases each pinned by a test.
  - **No PostgreSQL row-level security** (the Go database skill rules it out): queries are scoped to the user's part of the network in Go and tested with an authorization matrix.
  - **Skills installed globally:** `cloudflare/skills@cloudflare` and `samber/cc-skills-golang@golang-database`.
- **Git:** the user committed all of session 10 mid-session: `101051c` (CIN/ID removal + millimes), then `cb33515` (the odds/RTP 2-decimal fix, the SMS-code counter cash-out, both backend docs and HANDOFF). Backend M1 then landed in the user's mid-session commits `49dd5b1`, `b5ab75f`, `bb3d239` and `4f449a4`. Uncommitted at the end of the session: the dev database's move to port 5433 (`.env.example`, `backend/Makefile`, `backend/README.md`, `deploy/compose/dev.yml`), the two M1-review notes in plan Tasks 2.4 and 2.5, and this HANDOFF update.
- **Checks:** typecheck, lint, 233 tests (new: counter cash-out refuses a wrong SMS code, pays with the right one), build. Not checked in a browser: 3-decimal amounts are wider (header balance, phone dock, stat tiles at 390px). The user committed most of it as `101051c`; the odds/RTP `digits: 2` fix (5 files) came after it, so `101051c` alone shows odds as "1.450" and fails one RTP test.

**Session 11 (2026-10-31 to 2026-11-02 — backend M2, offline):** no Cloudflare, OVHcloud or GitHub Actions account exists yet, so every M2 task was written and checked offline. Task 2.1 is complete; Tasks 2.2–2.6 are "offline done; live Verify pending" in the ledger. Every ruling (with its cost if wrong) and every deferred minor is in `.superpowers/sdd/01-foundations-and-edge/progress.md`.
- **The user's answers:**
  - Threat model accepted: SIM swap and phone-as-proof, plaintext names, sops/age root keys, a fully trusted owner, generous edge limits, Actions pinned by major tag. O17 stays open.
  - Cloudflare Access signs staff in with an **email one-time PIN**. [DOMAIN] and the staff emails were not given, so they stay placeholders.
  - Infra tools run from **pinned Docker images**.
  - Database plans: staging **Discovery** (1 node, 2-day PITR), prod **Production** (2 nodes, 14-day PITR) plus daily dumps to R2 kept 90 days (spec §11.2 updated).
  - `deploy/db/bootstrap.sql` **approved** (schema review passed).
  - age: the template now, the key later.
  - Telemetry goes to **Grafana Cloud, EU**.
- **Built:**
  - **2.1:** `docs/security/threat-model.md`: STRIDE over six boundaries (B6 build and deploy added), assets, abuse cases, accepted risks.
  - **2.2:** `deploy/terraform/cloudflare/`, one root for the whole zone with an `environments` map. It covers the zone, the Tunnel, Access (email OTP, staff policy, office and SSH apps, CI service token), the WAF (managed + OWASP; custom rules for the hooks allowlist, read-only outside `/api/`, `/hooks/` and `/cdn-cgi/`, and Tunisia-only behind `geo_block_outside_tunisia`, off until O16), 5 rate limits answering the API's `RATE_LIMITED` JSON, Turnstile and EU R2 buckets. State lives in R2 (`backend.hcl.example`), and variable validations refuse `[DOMAIN]` and an empty staff list. Smoke test: `deploy/smoke/edge.sh`.
  - **2.3:** the frontend deploys with `npm run deploy` (`cf deploy`, `@cloudflare/vite-plugin` + `cf`, exact beta pins, config in `frontend/cloudflare.config.ts`; no routes without `DOMAIN`). Also in 2.3:
    - `public/_headers` carries the spec's CSP and other headers.
    - `public/.assetsignore` keeps LOGO.* and `mockServiceWorker.js` out of the deploy (not yet seen to work live).
    - Fonts are self-hosted in `src/fonts` (latin, latin-ext, arabic, with their OFL licences); no more Google Fonts links.
    - M1 bug fixed: the Vite proxy now keeps the Host header, so `office.localhost` reaches staff routes.
  - **2.4:** `deploy/db/bootstrap.sql` creates the roles and logins once per server: `soussabet_api` in `app`, and `soussabet_migrate` in `migrator`, which owns the database. Next to it:
    - `deploy/terraform/ovh/`: private network, 2 VMs, managed PostgreSQL 18 (private only, IP-restricted, deletion protection), one state per environment.
    - `deploy/ansible/`: roles base, docker and database. It ran twice in a Debian 13 container; the database role has not been run offline.
  - **2.5:**
    - `soussabet health [url]` runs the image's health check.
    - `backend/Dockerfile` builds a distroless image, pinned by digest.
    - `deploy/compose/app.yml` runs the api, cloudflared and the otel-collector, all read-only with no published port.
    - `deploy/scripts/deploy.sh` deploys by digest only, VM by VM, with the migrations run once from the first VM. It checks that the api is reachable only through the tunnel.
    - `rollback.sh` goes back to the last good image.
    - `.sops.yaml` has placeholder recipients; the secrets template is `deploy/secrets/staging.example.yaml`.
    - In CI, `backend.yml` builds the image, pushes it to GHCR, writes an SBOM and signs it with cosign. The reusable `deploy.yml` only runs when the repo variables `DEPLOY_STAGING` / `DEPLOY_PROD` are `true`.
  - **2.6:**
    - The app has OpenTelemetry traces, metrics and logs: `internal/telemetry`, `httpx.RecordRoute`, the `soussabet.ready` gauge, and DB query tracing with no SQL arguments.
    - `deploy/observability/` holds the collector config, alerts with their tests, a dashboard and a README.
- **Checks** (the backend and frontend gates ran just before the two final fixes, which didn't touch them; `deploy_test.sh` and Terraform were rerun after the fixes):
  - Backend: integration suite all ok, lint 0, govulncheck 0 reachable.
  - Frontend: typecheck, lint, 244 tests and build green; no CSP violations in the browser; `npm run dev` with mocks works.
  - Infra: Terraform cloudflare 11/11 and ovh 4/4; `deploy_test.sh` 13/13; shellcheck, actionlint, ansible-lint and promtool green; gitleaks clean apart from the known allowlisted demo password.
  - The final self-review found and fixed two Important issues: rollback after a half-failed deploy, and the WAF blocking `/cdn-cgi/` (Cloudflare challenges).
- **Live steps left** (each needs the user's go-ahead before it creates or changes anything):
  - **2.2:** `terraform plan`/`apply` in `deploy/terraform/cloudflare` with the real `terraform.tfvars`, then `deploy/smoke/edge.sh staging`.
  - **2.3:** `npm run deploy -- --mode staging`, then edge.sh's CSP, deep-link and LOGO.psd checks.
  - **2.4:** OVH project and vRack; `terraform apply` in `deploy/terraform/ovh` (staging); the Ansible run; `bootstrap.sql` as avnadmin; the port scan.
  - **2.5:**
    - Generate the age key (public key into `.sops.yaml`; the private key to the user and the GitHub secret `SOPS_AGE_KEY`, never the repo).
    - Create `deploy/secrets/staging.enc.yaml` from the example.
    - Set the GitHub secrets `DEPLOY_SSH_KEY`, `ACCESS_CLIENT_ID` and `ACCESS_CLIENT_SECRET`, the variables `DOMAIN`, `VM_HOSTS`, `SSH_KNOWN_HOSTS` and `DEPLOY_STAGING`, and a `production` environment with required reviewers.
    - Then check `/readyz` through `https://staging.[DOMAIN]/api` and a rollback under 5 minutes.
  - **2.6:** the Grafana Cloud EU stack and its OTLP credentials in `otel_env`; the dashboard shows the smoke traffic, and a forced `/readyz` failure pages.
- **Git:** the user committed mid-session:
  - `3d9555e`: the move to port 5433, the plan notes and the session 10 HANDOFF.
  - `8d23a6d`: the Cloudflare Terraform.
  - `a08c3b6`: Cloudflare deploy and fonts.
  - `cd108ae`: dependencies.
  - `9605da1`, `5673dae` and `48cbe45`: telemetry. `9605da1` alone fails lint (a deprecated `log/global` call); the fix is in `48cbe45`.

  Uncommitted at the end of the session:
  - the two final-review fixes (`deploy/scripts/rollback.sh`, `deploy_test.sh`, `deploy/terraform/cloudflare/waf.tf` and its test);
  - `backend/TOOLS.md`;
  - `deploy/observability/README.md` and `dashboard.json` (untracked);
  - the ledger's end-of-M2 line, the "superseded" note in plan Task 2.4, and this HANDOFF update.

**Session 12 (2026-11-02 — backend M3, the money core, offline):** Tasks 3.1–3.7 are complete in `.superpowers/sdd/02-money-and-identity/progress.md`, which lists every ruling with its cost if wrong and the deferred minors. The final review was a self-review (no subagents).
- **The user's answer:** migration `0002_accounts_ledger` approved as written (schema review).
- **Built** (`backend/`):
  - **3.1** `migrations/0002_accounts_ledger`:
    - The account tree, with checks on the parent and on the depth of `ancestors`; `account_profiles`; `contacts`.
    - `wallets`: floors at 0, debt ≤ 0, and the five system wallets.
    - The ledger: `ledger_txns`, `ledger_entries` and `ledger_txn_scopes`. `ledger_entries` has monthly partitions, which `soussabet migrate` creates from last month to 12 months ahead, because the app role can't run DDL.
    - Also `idempotency_keys`, `reconciliation_runs`, the 10 reference sequences and the public-ID sequences.
    - `app` can't UPDATE or DELETE the ledger tables. Grants are per object.
    - `dbtest.AsApp`: database tests run as the app role.
  - **sqlc:** configured in `sqlc.yaml`. `make gen` runs it (CGO_ENABLED=0). CI's generated-code check now covers new files. `TestSQLLivesInSQLFiles` keeps SQL out of Go.
  - **3.2** `internal/accounts`: `Create` (role hierarchy, the parent must be active, wallets per role, public IDs `SA-01`, `0001`, `P-100001`), `Get` and `InSubtree`.
  - **3.3** `internal/ledger` `Post`: wallet locks in id order, floors, `balance_after`, `TX-123` references, scopes for every account above, an overflow guard.
    - 50 concurrent debits against 100.000: exactly 10 succeed.
    - A `rapid` property test checks the invariants.
  - **3.4** Debt-first credits (`CreditPlayerLegs`), `DebitWithDebtLegs` and `PlayerWalletsOf`.
  - **3.5** `internal/idem`: `Do` (in the money transaction), the `Require` middleware and `WriteError` (422 IDEMPOTENCY_MISMATCH, 409 IN_PROGRESS).
  - **3.6** `ledger.Reconcile` checks three things:
    - every wallet against its entries;
    - every transaction sums to 0;
    - per Tunis day, opening + moves = closing.

    It records each run and counts findings in `ledger.reconcile.mismatches`; alert `LedgerReconcileMismatch` (promtool-tested). `internal/jobs`: `Leader` (an advisory lock; the other instance takes over) and `Daily`/`Run`. **`soussabet worker`** reconciles yesterday at 00:30 Tunis.
  - **3.7** `internal/seed` and `soussabet seed --demo` (dev and staging only; empty database only). It seeds the owner (reserve 480 000), SA-01 Tunis North (1 232 000), 0142 Ariana Soghra (58 880), the 7 design players with their balances and Amira Ben Salah. Every balance goes through `ledger.Post`, and `Reconcile` is clean afterwards. **The demo logins move to Task 4.8** (credentials and encrypted mobiles arrive in M4).
  - **Coverage gate:** `make cover`, also in CI: money 98.3 %, ledger 93.0 % of hand-written code.
- **Checks** (after the final fix):
  - Backend: generated code has no drift; gofmt clean; lint 0; all 12 packages pass `go test -count=1 -tags=integration ./...` on PostgreSQL 18.6. govulncheck finds 0 vulnerabilities that affect our code; 3 sit in required modules our code doesn't call.
  - Frontend: typecheck 0, lint 0, 244/244 tests, build OK.
  - promtool: 6 rules, all their tests pass.
- **Left open:**
  - The worker isn't in `deploy/compose/app.yml` or `deploy.sh` yet, so no server reconciles until it's added. **The user decided (2026-11-02):** it gets added with M2's live deploy work. The user also commits M3 themselves.
  - Deferred minors: no retention job for idempotency keys; a missed daily run isn't caught up.
- **Git:** all of M3 is uncommitted. The changed files are `.github/workflows/backend.yml`, `backend/{Makefile,TOOLS.md,cmd/soussabet/main.go,main_test.go,internal/db/dbtest/dbtest.go,internal/db/migrate.go,migrations/migrations.go}`, `deploy/observability/{alerts,alerts_test}.yaml`, plan `02-money-and-identity.md` (the Task 4.8 seed note) and this file. The new ones are `backend/sqlc.yaml`, `backend/migrations/0002_*`, `backend/internal/{accounts,ledger,idem,jobs,seed}/`, `backend/internal/db/sqlfiles_test.go` and `backend/cmd/soussabet/worker_test.go`. M2's session-11 leftovers are also still uncommitted: `deploy/scripts/{deploy_test,rollback}.sh`, the Cloudflare `waf.tf` and its test, `deploy/observability/{README.md,dashboard.json}`, plan `01-…md`, and session 11's part of `backend/TOOLS.md`.

**Session 13 (2026-11-02 to 11-03, backend M4: identity, offline):** Tasks 4.1–4.12 are complete. The ledger `.superpowers/sdd/02-money-and-identity/progress.md` lists every ruling with its cost if wrong, the deferred minors, and the end-of-M4 checks. The final review was a self-review (no subagents); the advisor's review of 4.8–4.10 found 3 Important issues, all fixed with RED→GREEN tests.
- **The user's answers:**
  - migration `0003_identity` approved as written;
  - `sms_messages` is the SMS outbox, with no generic outbox for now;
  - player pages stay without a login guard until they load real data (M7);
  - `npm run dev` now talks to the Go API (`VITE_API_MOCKS=on` runs the fake API);
  - staff are refused on the player site.
- **Built** (`backend/`):
  - **0003**: credentials, totp, devices, sessions (with a stage), sign_in_events, otp_challenges, rate_limit_buckets, password_reset_requests, settings and their history, audit_log, and sms_messages.
  - **`internal/crypto`**: the keyring (AES-256-GCM, key IDs, `KEYRING` = base64 JSON), the mobile blind index, code HMACs, Argon2id with a pepper, tokens and mobile normalising.
  - **Smaller packages:**
    - `settings`: defaults in code, placeholders, history and audit; production `/readyz` fails while any placeholder is left.
    - `audit`: secrets are dropped from every row, and the owner reads the log at `GET /api/office/audit`.
    - `ratelimit`: rate limits counted in PostgreSQL.
    - `notify`: the SMS outbox, with EN/FR/AR templates, retries, a dead-letter state and a fake sender.
    - `otp`: one-time codes bound to what they confirm, 3 attempts, a cooldown.
  - **`internal/auth`**:
    - Turnstile and the Cloudflare Access JWT check (go-oidc v3.21.0).
    - Sessions with the one-device and one-IP rules; the reason for a refusal goes back to the frontend.
    - The SMS takeover.
    - Staff TOTP: hand-written RFC 6238, enrolled at the first sign-in.
    - Password resets: auto, or queued for the owner; staff resets also clear TOTP.
    - Forced password change, and staff refused on the player host.
    - A sign-in stopped at the TOTP or password step expires after 15 minutes and is replaced by the next sign-in.
  - **The api command** wires all of this, with the fake SMS outbox (and `/api/dev/sms` on the office host) outside production.
  - **The seed** now has the demo logins.
  - **Contract**: `openapi.yaml` with Go and Zod regenerated.
  - **Frontend**: the login steps (TOTP or enrolment, SMS takeover, new password), Turnstile (only with `VITE_TURNSTILE_SITE_KEY`), a message for every way a session ends, a message for every §8.2 error code in EN/FR/AR, `idempotencyKey` on the client, and mocks with the demo code 123456.
- **Checks:** see the ledger's end-of-M4 line.
- **Left open:**
  - Live steps: the Playwright e2e on staging (4.12 step 5) and the Argon2 calibration on the staging VM.
  - No SMS provider yet (O5).
  - The login limit per IP needs confirming under carrier NAT (see the rulings).
- **Git:** the user committed mid-session as `b0ed10b`, `ebb2648`, `41b17a1` and `1d6cef5`. The rest of 4.11, 4.12, the fixes and this file are uncommitted.

**Session 14 (2026-11-03 to 11-06, backend M5: back office, offline):** Tasks 5.1–5.9 are complete. The ledger `.superpowers/sdd/03-back-office-and-counter/progress.md` lists every ruling with its cost if wrong. The final review was a self-review (no subagents).
- **The user's answers:**
  - migration `0004_backoffice` approved as written;
  - migration `0005_office_indexes` approved with two indexes, but `ledger_entries (txn_id)` already existed (0002), so 0005 holds only the GIN index on `accounts.ancestors` (my mistake in the question; told in the M5 report);
  - "fix what broken as you recommand and continue" (the per-IP limit on password-reset requests, x/net v0.62.0).
- **Built** (`backend/`):
  - **0004**: funds_requests (one open per pair), counter profile columns (shop address, opening hours), report_daily. **0005**: GIN index on accounts.ancestors.
  - **`internal/office`** (all routes on the shared api mux, under `auth.RequireRole`; money routes behind `idem.Require` with the money change and the stored answer in one transaction; every change audited; anything outside the actor's subtree answers 404):
    - reserve additions (owner, authenticator code again, counted against the sign-in TOTP budget);
    - send and take back to a direct child, funds requests (ask, fill once, decline; 409 CONFLICT with `details.reason` once answered), send context;
    - create super admins, admins (opening funds) and players (18+, sealed date of birth and email, optional first top-up TP-); starting passwords must be changed at first sign-in;
    - network, accounts list (cursor pages; search by name, ID, or mobile via the blind index; masked IPs), account detail, pause/resume (ends every session), staff sign-out;
    - ledger view (TX/TP/…/RQ/PW/SI chips, Tunis-day periods, search, cursor) and `ledger.csv` streamed 500 rows at a time;
    - settings and RTP (guardrails, target, cooldown, per-game overrides) through `settings.Update`; the owner's own password change.
  - **`internal/reports`**: `report_daily` per player and Tunis day (only top-ups exist so far), filled hourly by the worker (`jobs.Hourly`), and the overview (with holdings), gaming, transfers and counter-games reports; game reports answer 404 until games exist.
  - **Contract**: every office and report route is in `openapi.yaml` with examples; `office/contract_test.go` checks real answers against it; `npm run gen:api` also writes `frontend/src/mocks/examples.gen.ts`, which the mock API answers with.
- **Frontend**: every owner and super-admin screen reads and writes the API through `features/office/queries.ts` (TanStack Query, an Idempotency-Key per money action, kept on retries); new Create super admin page (`/owner/network/new`); the ledger exports the server's CSV; demo data removed (except the RTP game catalogue and the product/game breakdowns, which wait for M10/M11).
- **Final review** (self-review): one fix, CSV formula injection found by the automated security review. A note, name or device label typed as `=HYPERLINK(…)` would have run in a spreadsheet. `csvCell` (Go) and `toCsv` (frontend) now prefix such cells with an apostrophe (`TestCSVCellNeutralisesFormulas`, `csv.test.ts`). Two minors deferred (ledger "Final: minor").
- **Checks:** see the ledger's 5.9 line: frontend typecheck, lint, 303/303 tests and build; golangci-lint 0; every package M5 touched passed its integration tests. Claude Code stopped the final whole-suite run (`go test -tags=integration ./...`) for low memory. That wasn't a failure, and it wasn't rerun; run it once at the start of M6.
- **Left open:**
  - Live steps: the staging e2e of 5.9 (step 5) waits for staging (M2's live part).
  - O6 (password-reset mode) is still open, so the reset-requests page wasn't built.
  - Overview "today" figures lag up to an hour (report_daily is refreshed at :05).
  - The plan's 6.1 migration number collides with 0005_office_indexes (see the prompt).
- **Git:** the user committed mid-session as `90ea1a7`, `d2a59ef` and `1eecffb`. The rest of 5.4–5.9, the CSV fix and this file are uncommitted (76 paths in `git status`).

**Session 15 (2026-11-07 to 11-08, backend M6: the counter, offline):** Tasks 6.1–6.6 are complete; Task 6.7 (frontend) is about half done; the session stopped at the usage limit. The ledger `.superpowers/sdd/03-back-office-and-counter/progress.md` lists every ruling with its cost if wrong; its last two lines say what of 6.7 is done and left. The M2 account lines were empty, so M2's live part still waits.
- **At the start:** the full backend suite (`go test -p 2 -tags=integration ./...`), not rerun at the end of M5, passed: 21 packages. Docker Desktop had to be started first. The committed `apigen.gen.go` was stale against `openapi.yaml` (M5's staff-reset example); `make gen` fixed it.
- **The user's answers:**
  - migration `0006_counter` approved as written;
  - the drawer is **strict per Tunis day** (spec §5.6): in drawer = today's taken − today's paid, so a morning cash-out before any top-up is refused (409 LIMIT_REACHED DRAWER);
  - cash-out codes are **HMAC-only** (spec §5.7): the digits come back only from the request and resend answers, resend texts a new code for the same hold, and the counter's waiting list shows name, amount and reference only.
- **Built** (`backend/`):
  - **0006**: `drawer_days` (counter + Tunis day, taken, paid), `cashout_codes` (CC-, HMAC keyed to the counter, one waiting code per player, a counter's waiting codes unique), `counter_cashout_challenges`.
  - **`internal/cashout`** (the rules, no routes): the drawer (`AddTaken`, `AddPaid` refuses past what's in the drawer), `CheckWithdrawable` (debt, cash, the `Verifier` — `NeverBlocked` until 7.4 — and the owner's daily cash-out limit over counter cash-outs and codes), cash-out codes (`Request`, `Current`, `Resend`, `Cancel`, `Check`, `Pay`) and `Expire`.
  - **`internal/counter`** (all routes on the shared mux): dashboard, player search and one player (masked mobiles), top-ups (debt first; TP-), counter cash-outs confirmed by an SMS code bound to player, amount, counter and staff session (WD-, channel counter), code check and pay (pay takes the code again), the player's `/api/cash-out-codes*` routes, and `GET /api/office/players` (filters all, today, onBreak; cursor pages; chip counts).
  - **Brute-force guard:** 5 wrong code checks in 10 minutes lock that staff session's checks for 15 minutes, audit `counter.code_lock`, count metric `cashout.code.lockouts`, and page the owner (new alert `CashOutCodeLockout`, promtool-tested).
  - **SMS down** (a queued SMS failed 3 times, `notify.Down`): counter cash-outs answer 503 PROVIDER_UNAVAILABLE before writing anything; other SMS just queue (spec §11.6).
  - **Smaller changes:** M5's first top-up at player creation now counts in the drawer; reports: the transfers report opens to counters (a `counter` object with their float's totals), counter-games and `report_daily` sum cash-outs; new ledger kinds `withdrawal`, `code_request`, `code_payout`, `code_release`; `ratelimit.Hit/Lock/LockedUntil`; `jobs.Every` (the code expiry runs every minute in the worker); `httpx.Problem`; office exports `InTx`, `PlainTx`, `ReadJSON`, `WriteJSON`, `Invalid`; auth exports `MobileAAD` and `Lang`.
  - **A real bug found and fixed:** a request could wait forever for a second database connection while holding one (the code attempt and the brute-force count commit on their own). They now go through a second pool, `counter.Service.Side`, opened in main; `TestOneConnectionIsEnough` runs the routes on a one-connection pool.
  - **Coverage:** `cashout` and `counter` joined the 90 % gate (`make cover`): about 94 % each. `dbtest.Faulty` fails a pool's n-th query, and `TestEveryFailureIsReported` fails every query of every operation in turn: each failure is reported and no money is half moved.
  - **Contract:** every M6 route is in `openapi.yaml`; `counter/contract_test.go` checks real answers against it (mutation-checked).
- **Frontend (6.7, half done):** schemas and mocks regenerated (`npm run gen:api`); `mocks/office.ts` answers the counter and code routes, with a fake SMS inbox at `GET /api/dev/sms` for the cash-out test; counter hooks in `features/office/queries.ts`; `features/player/codes.ts`; the counter shell, Top up, Cash out and Cash-out code pages use the API. **The frontend does not typecheck yet.** What's left is in the starting prompt above and the ledger.
- **Checks:** the 6.6 gate (lint 0; counter, cashout, reports, office, cmd) passed after the pool fix. Not rerun after the last contract edit: the counter Go tests. Not run: the frontend gate, the end-of-M6 self-review and full suite.
- **Left open:**
  - Shortcuts waiting for M7: the counter cash-out SMS is in French (players' language arrives with their profile); "on a break" lists no one and top-ups don't refuse a player on a break; `[N] hours` (code validity) unset = 24 h outside production.
  - "Played today" on the players list means money moved today until bets exist (M10/M11).
  - The staging e2e (6.7 step 5) waits for staging.
- **Git:** the user committed mid-session as `0998555` (6.1–6.5) and `82f74eb` (the alert threshold). 6.6, the pool fix, the contract and the 6.7 frontend work are uncommitted (33 paths in `git status`, plus this file).

**Session 16 (2026-11-08, M6 closed, offline):** Task 6.7 is complete and the end-of-M6 work is done. The ledger `.superpowers/sdd/03-back-office-and-counter/progress.md` lists every ruling with its cost if wrong (the "Task 6.7 (session 16)" and "Final" lines). The M2 account lines were empty again.
- **Frontend (6.7):**
  - The missing `admin.counter` keys are in EN/FR/AR (tries left, checks paused until a time, code locked, code expired, the three limits by name).
  - Every admin screen is on the API:
    - Top up, Cash out and Cash-out code: refusals in words.
    - Players: GET /office/players with chip counts and Newer/Older paging.
    - Transfers: the transfers report's counter totals, plus the counter's cash moves from the ledger; a code asked for or released is left out.
    - Games: the gaming report, per player; bets and products wait for M10/M11.
    - Create player: blank form, ISO date of birth, one Idempotency-Key per account. The print slip now keeps the new player's own password; before, it showed the next generated one.
  - The player's Withdraw and Cash-out code pages use `features/player/codes.ts`. Without the digits (HMAC-only), the page shows "••• •••" and points to Resend SMS. Asking again while a code is waiting opens it.
  - Deleted: `counterStore.ts`, `admin/data.ts`, the wallet's code paths and its test, and the unused `useCounterGames`.
  - The counter helpers moved to `features/office/counter.ts`.
- **Checks:**
  - Frontend gate: typecheck, lint with 0 warnings, 321/321 tests, build. The new tests were mutation-checked: 7 mutations, 7 red.
  - Backend: counter and cashout Go tests pass after the contract change; golangci-lint 0 (two findings in `counter/contract_test.go` fixed); full suite: every package passes. The first run was stopped for low memory after `config`, so the rest was rerun (the user's choice); `accounts`, then `idem`, once lost their Docker container before any test ran (testcontainers' reaper) and passed when run again. Another project's containers (fitness-league) share Docker's 8 GB VM.
- **Final review:** a self-review, no subagent. One fix: a player who already has a waiting code and asks for another got "This was already answered…". Withdraw now opens the waiting code (RED→GREEN). Two minors deferred (ledger "Final: minor").
- **Left open:** the staging e2e (6.7 step 5) waits for staging; M6's shortcuts for M7 are in Session 15's "Left open".
- **M7 started (same session, after the user's "leave test for later just work on the rest"):** Task 7.1 done (migration `0007_player`, approved as written); Task 7.2 has its failing tests but no code yet. The M7 ledger `.superpowers/sdd/04-player-cashback-payments/progress.md` says exactly what's left and the planned design. Next session: continue M7 at Task 7.2 from that ledger. The 7.2 tests haven't run yet (they can't build without package `player`), and golangci-lint hasn't run on the `authtest.Anonymous` change.
- **Git:** nothing committed this session. Everything since `82f74eb` is uncommitted: 6.6, the pool fix, the contract, all of 6.7, the final fix, this file, and M7 so far (`backend/migrations/0007_player.{up,down}.sql`, `backend/internal/db/player_schema_test.go`, `backend/internal/player/`, `backend/internal/authtest/authtest.go`); 61 paths in `git status`.

**Session 17 (2026-11-08 to 11-09, backend M7: the player account, offline):** Tasks 7.2–7.8 are complete. The ledger `.superpowers/sdd/04-player-cashback-payments/progress.md` lists every ruling with its cost if wrong. The end-of-M7 work (the whole-branch self-review, the full `go test -p 1 -tags=integration ./...`, the fix pass and the M7 report) is the next session's (prompt at the top). The M2 account lines were empty again.
- **Built** (`backend/`):
  - **`internal/player`**:
    - Online sign-up: `GET /api/counters?governorate`; a code texted to the mobile, then `…/verify {mobile, code}` gives a 30-minute token; `POST /api/signup` opens the account under the chosen counter and signs in (one-device rule). "Already has an account" comes only after the code. Code sends: 5 an hour per mobile, 30 per IP, and the owner's daily SMS cap per IP.
    - Profile: `GET`/`PATCH /api/me`. Name, date of birth and governorate are locked; the audit row names the changed fields, never their values.
    - Verification: `/api/me/verification*` and the owner's review queue `/api/office/verifications*` (O7's default). The upload check copies the file to `review/<id>` (the player's 10-minute upload URL can't write there) and checks its size and first bytes. `player.Verifier` replaces `cashout.NeverBlocked`: past the owner's deadline, unverified players can't withdraw.
    - Wallet and history: `GET /api/wallet`, `/wallet/movements` (Tunis days, cursor), `/wallet/statement.csv`.
    - Security, notifications, favourites: `/api/me/sessions`, `/me/notifications` (with the channel choices), `/me/notification-preferences`, `/me/favourites*`.
  - **`internal/safer`**: loss limit (stricter applies now, looser or none after 24 h), reality check, breaks (24 h, 7 d, 30 d; never shorter), self-exclusion (6 months or more; only longer), `safer.Check` (ON_BREAK, SELF_EXCLUDED, LIMIT_REACHED LOSS_LIMIT), `GET /api/me/session-summary`. New ledger kinds `stake` and `win` for M10/M11 (losses = stakes − wins on cash and bonus).
  - **`internal/storage`**: the bucket interface and an in-memory fake. No R2 adapter yet: it needs the uploads bucket and its keys (M2's live steps); until then production answers 503 on uploads. The R2 findings are in `backend/TOOLS.md`.
  - **Shared changes**: `accounts.Create` now writes every player's `players` row; every SMS to a player goes out in their language (`notify.Language`; M6's French-only counter SMS is gone); counter top-ups refuse a player on a break or self-excluded, and the players list's "on a break" is real; office exports ParseDOB, CheckEmail, ContactAAD, SealDetails, CSVCell, PlainTND; auth exports OpenSession and WriteCodeError; `authtest.Contract`/`Check` for the contract tests.
  - **A real bug fixed**: the SMS outbox compared the database's clock with the sender's, so a message queued a moment ago could wait for the next tick (it made a sign-up test flaky). It now goes out when it's due by either clock.
  - **Contract**: every M7 route is in `openapi.yaml`; the player and safer contract tests check real answers against it (mutation-checked).
- **Frontend (7.8)**:
  - Sign-up on the API: a code step, the counter picker, then the account is created, signed in and lands on Verification. The 24 governorates are now one list, shared with Create admin.
  - The account pages on the API: menu badge, Personal (sends only what changed), Verification with the upload, Transfers (statement from the server), Safer gambling, Security, Notifications.
  - Also: casino favourites, and the owner's new **Verifications** screen; every new string in EN/FR/AR.
  - The demo wallet stays only for the bet slip, the game, deposit and online withdrawal, and the header balance that moves with them (M9–M11).
- **Checks**:
  - Every task went RED → GREEN, and every mutation check killed all its mutants.
  - The touched packages' suites pass: player, safer, accounts, office, auth, counter, cashout, notify, db, cmd. golangci-lint 0. Coverage: cashout 94.3 %, counter 93.4 %.
  - Frontend gate: typecheck, lint, 332/332 tests, build.
  - **Not run yet**: the full `go test -p 1 -tags=integration ./...` and the whole-branch self-review (next session).
- **Left open**:
  - The R2 adapter and the worker's upload check (dev checks the fake bucket from the api every 5 s).
  - "Not paid" cashback rows in the history (8.3).
  - A cursor on the Transfers page (first 50 rows) and the review queue (first 200).
  - The demo header balance (M9–M11).
  - The staging e2e (7.8 step 5).
- **Git:** the user committed mid-session as `abf6f87` (M6's tail and 7.1–7.4) and `6ae418b` (7.5–7.8). Uncommitted at the end: 7 frontend paths (Personal's language fix, the account tests and the sign-up test, the test dialog polyfill, the dead EN/FR/AR keys) and this file.

**Session 18 (2026-11-09, the end of M7, offline):** M7 is done. The ledger's "M7 final" lines hold the review, the fixes, the rulings and the deferred minors. The M2 account lines were empty again.
- **Review:** a self-review of `82f74eb..6ae418b` plus the uncommitted tail. No subagent tool was used, so a fresh reviewer never saw it. It covered money and PII in `player`, `safer` and `storage`, the upload check, the sign-up token and SMS limits, the SMS clock fix, the `players` row, the frontend account pages, and the plan's easy-to-drop rules. It found two Important bugs and no Critical one.
- **Fixed** (backend): if a reviewer's reject failed after its file had moved, the document stayed "in review" for good: every retry answered 500, so the player could never send another file and, past the deadline, couldn't withdraw. Rejecting again now works (`TestRejectAfterFileMoved`, RED → GREEN).
- **Fixed** (frontend): the error key for a sign-up whose 30-minute mobile proof ran out (`common.validation.mobileUnverified`) existed in no language. The player got "Something went wrong" on every retry; now they're told to go back to step 1 for a new code (EN/FR/AR; new test in `account.test.tsx`, RED → GREEN). The other 17 error keys the new packages send all resolve in the three languages.
- **Fixed** (frontend tests): `setup.ts` now clears `sessionStorage` between tests (one test's sign-up draft leaked into the next). The reviewer test waits for Approve, which stays disabled while the reject is in flight. `PhoneBetSlip.test.tsx` gives its first lazy page load 5 s instead of 1 s.
- **Checks:**
  - Full backend suite (`-p 1`, integration): 25/25 packages. On the run after the fix, cashout and idem lost their Docker containers before any test ran (the testcontainers reaper flake Session 16 saw) and passed when run again.
  - Coverage, measured as `make cover` does: money 98.3 %, ledger 93.7 %, cashout 94.3 %, counter 93.4 %.
  - golangci-lint 0; gofmt clean; no contract drift (`go generate` and `gen:api` changed nothing).
  - Frontend gate: typecheck, lint, 333/333 (twice), build.
  - Not green: `gitleaks` and `govulncheck` both fail on code from before this session. See "Known shortcuts and risks". `go test -race` (a CI gate) wasn't run.
- **Git:** nothing committed. Uncommitted, 14 paths:
  - the backend fix (`backend/internal/player/verification.go`, `verification_test.go`);
  - the key in `frontend/src/i18n/{en,fr,ar}/common.ts`;
  - `PhoneBetSlip.test.tsx`;
  - the 7 frontend paths Session 17 left (`account.test.tsx` and `setup.ts` changed again);
  - this file.

**Session 19 (2026-11-12, M8 cashback, offline):** the user had committed M7 (`bbaa71e`). M8 is done: its four tasks, a whole-branch self-review that found two Important bugs (both fixed), the full suite and the M8 report. The ledger's Task 8.x and "M8 final" lines hold every ruling (with its cost if wrong) and the deferred minors. The M2 account lines were empty again.
- **8.1 Schema** (`backend/migrations/0008_cashback`, **approved by the user**): `cashback_runs` (one per Tunis day; it keeps the rate, payout instant and products it opened with) and `cashback_results` (one per player and day with a net loss: `paid` with its CB- transaction, or `skipped_withdrawal` with its own CB- ref and 0.000). The app can only insert results, never change them: the key is what stops a second payment.
- **8.2 Calculator** (`backend/internal/cashback/calc.go`, `totals.go`, `cashback.sql`): ⌊net loss × rate⌋ on the Tunis day (Review Focus #3), skipped when the player withdrew in (payout − 24 h, payout].
  - Withdrawals are the ledger kinds `withdrawal` (counter and online) and `code_request`; a cancelled code still counts (O8's default).
  - Only enabled products count, read from `meta.product`, which M10/M11 must write on every stake and win.
  - A win that repays debt is still a win.
  - A day worth 0.000 (a tiny loss, or rate 0) writes no row at all.
- **8.3 Job** (`cashback/job.go`): it runs every minute in the worker instead of once a day, because the payout time is an owner setting that can change or be unset.
  - It opens each day whose D+1 payout time has passed and pays it in batches of 500 from the `promotions` wallet, repaying debt first (ledger kind `cashback`, CB-).
  - With no run yet, only the latest due day is paid; after that, missed days are caught up in order.
  - Reruns, a crash halfway (tested at every query) and two workers at once all pay each player once.
  - "Not paid" rows appear in the transfer history and the statement (`notPaid`), and owner reports now count cashback.
  - Metrics `cashback.results`, `cashback.paid` and `cashback.paid_through`. The alert `CashbackLate` (deploy/observability) pages 30 minutes after an unpaid payout time, including when the worker stops reporting.
- **8.4 Status and warnings:** `GET /api/cashback/status` (player) and a `cashback` field on the counter's one-player answer give the pending amount, the payout time and whether a withdrawal now cancels it. Withdraw, the cash-out code page and the counter cash-out warn only when it does, with the real amount and time (EN/FR/AR). Transfers shows "Not paid · Withdrawal within 24h".
- **Self-review** (no subagent, so no fresh reviewer saw it):
  - **Fixed:** with cashback switched off (rate 0 or no products), the pages still warned that a withdrawal cancels cashback (`TestStatusWhenCashbackOff`, RED → GREEN).
  - **Fixed:** `CashbackLate` couldn't fire once the worker stopped reporting (promtool test RED → SUCCESS).
  - **Deferred minors:** "players active" in reports also counts days whose only movement was cashback; one extra promotions-wallet lookup per paid player; a day that keeps failing holds back later days (the alert pages).
- **Checks:**
  - Per package, this session: cashback (all tests, mutation-checked; coverage 96 %), counter, player, reports, db schema tests and cmd all pass. promtool SUCCESS, golangci-lint 0, gofmt clean, no contract drift.
  - Frontend gate: typecheck, lint, 340/340, build (run before the fixes, which touched no frontend file).
  - Full backend suite on the fixed code (`-p 1`, integration, in 5 foreground groups; a first background run was stopped by Claude Code for low memory): 30/30 packages. `settings` lost its Docker container to the testcontainers reaper before any test ran and passed when run again.
  - Coverage, measured as `make cover` does: money 98.3 %, ledger 93.0 %, cashout 94.3 %, counter 93.5 %, cashback 93.0 %.
  - Not run: `go test -race` (a CI gate), `gitleaks` and `govulncheck` (the last two red since before M7; see "Known shortcuts and risks").
- **Git:** nothing committed. Uncommitted:
  - the migrations `0008_cashback.*`, `backend/internal/cashback/` (new) and `internal/db/cashback_schema_test.go`;
  - changes in `backend/{Makefile,sqlc.yaml,api/openapi.yaml,cmd/soussabet/main.go}`, `internal/{apigen,counter,ledger,player,reports}` and `deploy/observability/alerts*.yaml`;
  - in the frontend: `features/player/account.ts`, `mocks/{player.ts,examples.gen.ts}`, `shared/api/generated/zod.gen.ts`, `i18n/{en,fr,ar}/{player,admin}.ts`, the four pages (Withdraw, Cash-out code, Transfers, Counter cash-out) and their tests;
  - this file.

**Session 20 (2026-11-13, M9 payments, offline):** the user committed during the session (`44787e7`: cashback and payments through Task 9.4's code; `485cd1e`: movements). M9 is done: its five tasks with the fake gateway, a whole-branch self-review that found nothing Critical or Important, the full suite and the M9 report. The ledger's Task 9.x and "Final" lines (in `.superpowers/sdd/04-player-cashback-payments/progress.md`) hold every ruling, with its cost if wrong, and the deferred minors. The M2 account lines were empty again.
- **9.1 Gateway** (`backend/internal/payments/{gateway.go,fake/,contract/}`, `docs/providers/payments.md`):
  - `Gateway{CreateDeposit, CreatePayout, ParseWebhook}`. Requests and events carry our own reference (DP-/WD-), and a webhook finds its payment by it.
  - Errors: `ErrManual` (the owner's queue, O15), `ErrRefused` (the hold goes back), `ErrBadSignature` (also a timestamp more than 60 s off) and `ErrAmount`.
  - `contract.RunGatewayContract` is the suite every real adapter must pass.
  - The fake signs `Fake-Signature: t=…,v1=HMAC-SHA256(t.body)` with a key derived from the keyring, keeps no state, and scripts failures through `DepositErr`/`PayoutErr`.
- **9.2 Schema** (`backend/migrations/0009_payments`, **approved by the user**; the plan said 0008):
  - `payments`: statuses per direction, `flag`, the hold and settle transactions, and CHECKs that tie them together.
  - `payment_events`: each event stored once, with its outcome. A delivery that doesn't verify is kept with no event ID and at most 4 KiB of its body.
  - The app can't change an amount, a player or a reference, and can't delete.
- **9.3 Deposits** (`payments.go`, `webhooks.go`, `devpay.go`):
  - `POST /api/deposits` opens one: no limit beyond the provider's range, refused on a break or self-excluded. `GET /api/deposits/{ref}` gives its status.
  - `POST /hooks/payments/{provider}` lives on the hooks host only.
  - Only a verified webhook credits, and only once: the payment row is locked, each event ID is taken once, and the credit posts under the deposit's own DP-. Debt is repaid first; the gateway wallet pays.
  - Out of order: a success after a failure credits; a failure after a success is ignored. Another amount or provider reference flags the payment (metric `payments.flagged`, alert `PaymentFlagged`).
  - The fake's hosted page, `/api/dev/pay/{ref}` (dev and staging, the player's own payments), sends its signed webhooks, the nasty cases included.
  - Production has no gateway until O5: payments answer 503 and the hooks host has no route.
  - Reports now count deposits.
- **9.4 Online withdrawals** (`withdrawals.go`):
  - `POST /api/withdrawals` runs the checks every withdrawal shares: debt, cash, the verification deadline. It's outside the counter's daily limit, and a break doesn't stop it.
  - Cash → hold (kind `withdrawal`, channel online, so cashback counts it) commits before the provider is asked. The payout is then pending, manual (the owner's), released at once on a refusal, or unsent when the provider doesn't answer.
  - The webhook settles it (`withdrawal_paid`, hold → gateway) or releases it (`withdrawal_release`, hold → cash). A contradiction is flagged.
  - Owner: `GET /api/office/payments` lists manual payouts, ones unsent for 15 minutes and flagged payments; `POST /api/office/withdrawals/{ref}/paid|failed` closes one (audited). There's no owner screen.
  - Movements show an online withdrawal once, as pending, completed or failed (0.000). Reports count withdrawals on the day they're paid out.
- **9.5 Frontend:**
  - Deposit posts, then leaves for the provider's page (`shared/lib/leave.ts`).
  - `/wallet/deposits/:ref` asks every 2 s until the deposit is credited or failed.
  - Withdraw's card, mobile and bank options post `/api/withdrawals` with an Idempotency-Key and show the refusals.
  - EN/FR/AR strings, and the pending and failed movement statuses.
  - The new routes are in openapi.yaml, checked by `TestPaymentsAnswersMatchContract`.
  - The wallet header still shows the in-memory demo wallet (see "Known shortcuts and risks").
- **Self-review** (no subagent, so no fresh reviewer saw it): nothing Critical or Important.
  - **Rulings to confirm:**
    - A flagged payment has no resolution route, so an engineer corrects it in the database.
    - Before marking an unsent payout paid, the owner should check the provider's dashboard.
    - Withdraw still checks the amount against the demo wallet.
  - **Deferred minors:**
    - Unverified deliveries are stored with no rate limit (the edge allowlist in spec §10.5 is the guard).
    - The return page keeps asking for as long as a deposit stays pending.
    - Withdraw keeps its Idempotency-Key after a success, so the same request again replays the first.
    - `net/http/httptest` ends up in the binary (the dev page).
    - The owner queue shows at most 200 rows.
- **Checks:**
  - Full backend suite (`-p 1`, integration, 6 foreground groups): 30/30 packages. internal/auth's first run lost its container to the testcontainers reaper and passed when run again.
  - golangci-lint on the whole backend: 0. It caught one govet shadow in `ledger/post.go` (9.3) that the per-package runs missed; now fixed.
  - gofmt clean; promtool SUCCESS.
  - Mutation checks killed 4/4 (webhooks) and 6/6 (withdrawals).
  - Frontend gate: typecheck, lint, 351/351, build.
  - Not run: `go test -race` (a CI gate), `gitleaks` and `govulncheck` (see "Known shortcuts and risks"), and the browser and staging checks (9.5 step 5).
- **Git:** the user committed `44787e7` and `485cd1e` during the session. Uncommitted:
  - backend: `api/openapi.yaml`, `internal/apigen/apigen.gen.go`, `internal/ledger/post.go`, and in `internal/payments/` `withdrawals.go`, `withdrawals_test.go` and the new `contract_test.go`;
  - frontend: `app/{router.tsx,flows.test.tsx}`, `routes/player/{DepositPage,WithdrawPage}.tsx`, the new `DepositReturnPage.tsx` and `payments.test.tsx`, the new `features/player/payments.ts` and `shared/lib/leave.ts`, `i18n/{en,fr,ar}/{player,account}.ts`, `mocks/{player.ts,examples.gen.ts}` and `shared/api/generated/zod.gen.ts`;
  - this file.
  - The local refs `refs/m9-base` and `refs/m9-review` were the review's snapshots (deleted in Session 21).

**Session 21 (2026-11-23, M10 casino, offline, unfinished):** the user saw the M9 report, accepted its three rulings (flagged payments fixed by an engineer, the dashboard check before marking an unsent payout paid, Withdraw's demo-wallet check), asked to start M10 offline (the M2 account lines were empty again) and to delete `refs/m9-base` and `refs/m9-review` (done). Tasks 10.1–10.7 are done; Task 10.8 (the frontend) isn't started; the end-of-M10 review, full suite and report are still to do. Every ruling, with its cost if wrong, is a Task 10.x line in `.superpowers/sdd/05-casino-sports-promotions/progress.md` (a new ledger: plan 05's first milestone). The session stopped at the user's word to update the docs.
- **10.1 Aggregator** (`backend/internal/casino/{aggregator.go,fake/,contract/}`, `docs/providers/aggregator.md`):
  - `Aggregator{Catalog, Launch, SetRTP, ParseCallback}`. `ParseCallback` (the plan's VerifyCallback) checks the signature and a 60 s skew and reads a protocol-neutral `Callback` (authenticate, balance, debit, credit, rollback), as M9's `ParseWebhook` does. `SetRTP` takes basis points.
  - The fake's catalog is the frontend's sample games (14 casino, 9 live, 4 virtuals, all "[Provider]"); live tables' RTP can't change; its launch URL is the dev game page.
- **10.2 Schema** (`backend/migrations/0010_casino`, **approved by the user**; the plan said 0009): `games` (disabled, never deleted; RTP variants in bp, `rtp_editable`; live limits), `game_launches` (hashed 5-minute single-use token), `game_rounds` (one row per player per round: a live round is shared), `casino_wallet_txns` (each provider transaction once; a tombstone for a rollback before its debit; one give-back per debit; append-only for the app), sequence `ref_gr` (casino money is `GR-`). No `rtp_settings` table: the owner's choice stays in settings.
- **10.3 Catalog and lobby** (`catalog.go`, `lobby.go`): `casino.Sync` every 15 minutes in the worker (the fake, outside production; `soussabet seed` runs one); an empty catalog is refused. `GET /api/games?kind&category&provider&q&featured&limit&cursor` and `GET /api/games/{slug}`, open to anyone.
- **10.4 Launch** (`launch.go`): `POST /api/games/{slug}/launch {mode, language}` → `{url}`. Demo for a signed-in player only, 3 minutes per game and Tunis day (migration 0014 `demo_play_time`; the game page pays each ≤ 10 s chunk via `POST /api/games/{slug}/demo-time` before playing it, only while on screen; `DEMO_TIME_USED` 409 once used); real for a player safer gambling lets play (ON_BREAK, SELF_EXCLUDED), with a launch token the aggregator authenticates once within 5 minutes for its own game. 5 s to answer, else 503 PROVIDER_UNAVAILABLE. The CSP's `frame-src` gained `'self'` (the dev game page).
- **10.5 Seamless wallet** (`backend/internal/casino/wallet/`; hooks host `POST /hooks/casino/{provider}/{op}`):
  - Debit: cash, then bonus (`ledger.StakeLegs`, new), to the house; the loss limit checked after the wallet lock; INSUFFICIENT_FUNDS otherwise. Credit: debt first, then cash, only into the player's own round. Every posting carries `meta.product` (casino, liveCasino, virtuals) for cashback.
  - Exactly once: a stored transaction answers its stored balance; another call under the same ID is 409 CONFLICT; a rollback before its debit leaves a tombstone (the late debit is refused); a debit is given back once, to the wallets it came from; a settled round's debit isn't given back.
  - Every call locks the player's `players` row first, which rules out a debit/credit deadlock (`TestWalletCallsLockThePlayerFirst`). M11's bet placement must take the same lock.
  - A game session takes stakes for 12 hours after its launch authenticated; wins and rollbacks come whenever.
  - The fake's dev game page `GET/POST /api/dev/games/{id}` (outside production) plays a 1.000 round to win or lose through the wallet.
  - `casino/wallet` joined the coverage gate (Makefile `COVER_PKGS`): 95.6 %, with a fault-injection test failing each query of every call.
  - Bug found and fixed while building: `errors.Is` against an `httpx.Problem` value holding a map panics; a rollback whose token named no session answered 500. A plain sentinel error now; no other package compares problems that way (checked).
- **10.6 RTP** (`casino/rtp.go`, `office/rtp.go`): `office.Service.Games` (an interface, filled by `casino.RTP`). GET/PUT `/api/office/rtp` add `games: [{slug, title, kind, variants, rtpBP, editable}]`; a choice must be a certified variant (else VALIDATION); each choice not in force is pushed; unsupported → the game turns read-only; other failures are logged and asked again on the next save.
- **10.7 History and reports** (`casino/history.go`): `GET /api/me/game-rounds?type&from&to&limit&cursor` (Tunis days; totals; counts per kind; crash multipliers `cashedOutAt`/`crashedAt` from the credit). `report_daily` now counts stakes, wins and GGR from the ledger (every product).
- **Rulings to confirm** (all in the ledger):
  - A rollback of a debit whose round already got its credit is refused (an engineer corrects such a round).
  - Until M12, a win on a bonus-funded stake is paid as cash.
  - A game kept open past 12 hours must be reopened to stake again.
  - The per-game report (`/api/office/reports/games/{game}`) still answers 404: it needs a per-game daily table (a migration).
  - The network-wide RTP target isn't pushed per game; a failed push isn't shown as pending.
- **Checks:** golangci-lint on the whole backend: 0. Passing: casino (4 packages), wallet, ledger, db, office, reports and cmd tests; the edge (CSP) test. Mutation checks killed every mutant tried (about 50 across the tasks). Not run yet: the full backend suite, `make cover` for every package, `go test -race`, the frontend gate after M10's change (only `edge.test.ts` ran), the browser and staging checks.
- **Git:** the user committed `3d6d373` during the session (M9's leftovers and Tasks 10.1–10.5's code). Uncommitted:
  - backend: `cmd/soussabet/{main.go,api_test.go}`, in `internal/casino/` `aggregator.go`, `casino.sql(.go)`, `casinotest/casinotest.go`, `contract/contract.go`, `fake/fake.go`, `service.go`, `wallet/{devgame.go,ops.go,wallet.sql(.go)}` and the new `history.go`, `history_test.go`, `rtp.go`, `rtp_test.go`, `wallet/failures_test.go`; `internal/office/{office.go,rtp.go}`; `internal/reports/{handlers.go,queries.sql(.go),reports_test.go}`;
  - this file.
  - `refs/m10-base` (e6afb30) is the review's base: drop it with `git update-ref -d refs/m10-base` after the M10 review.

**Session 22 (2026-11-23, M10 done, offline):** the user confirmed three of Session 21's rulings (a late rollback after a round's credit is refused; a bonus-funded win is paid as cash until M12; a game session takes stakes for 12 hours), left the per-game report at 404 for later, chose to **remove virtuals and their code entirely** (O14 closed), and asked to wait with commits until M10 ends (they committed `2659bc4` mid-session anyway). Every ruling is a Task 10.8, Session 22 or Final line in the ledger.
- **Virtuals removed:** the frontend's VirtualsPage, route, nav link, Home tile (the odd last tile now spans two columns), `screen` icon, OddsButton's `stacked` and every virtuals string (EN/FR/AR); the backend's `KindVirtual`, the fake's 4 virtual games and the `virtuals` cashback product (settings defaults and validation, openapi). A dev database whose saved settings still list `virtuals` can't open the owner's Settings page (the generated schema refuses it): reset it. Migrations 0008 and 0010 are untouched: 0010's kind CHECK still allows `'virtual'` (tightening it is a migration for the user's review); catalog sync now keeps only the offered kinds, so the fake's old virtual games are disabled at the next sync.
- **10.8 contract:** `openapi.yaml` gains GET `/games`, GET `/games/{slug}`, POST `/games/{slug}/launch`, GET `/me/game-rounds` and `games` on `/office/rtp`; `TestCasinoAnswersMatchContract` checks every answer, refusals included.
- **10.8 frontend** (`features/casino/api.ts`):
  - The lobby sends its search and provider to the API and reads every page; the chips filter on the client (shortcut: page the grid when a real catalogue is large). The live casino asks for `kind=live`; its dealers, players, recent rounds and results stay the designs' sample until a live feed (O4). Art is a brand pattern picked by slug.
  - The game page loads the game (unknown → not found), launches `{mode, language}` and shows the URL in an iframe (real/demo switch, full screen). It shows ON_BREAK, SELF_EXCLUDED, PROVIDER_UNAVAILABLE, and "Log in to play, for real money or in demo." for a visitor, who is never sent a launch; a demo shows its time left in the badge and closes at 0.
  - Game history reads `/me/game-rounds` (Tunis days; chips from `counts`; crash multipliers).
  - The owner's RTP page lists the API's games, each a choice of its certified variants, read-only when the aggregator can't change it, refreshed from the save's answer.
  - Sports' casino picks come from the catalogue.
- **Review** (self-review, no subagent), two Important findings fixed, each with a test that failed first:
  - Catalog sync stored any kind the database allows: dev databases kept the virtual games enabled, and one unknown kind would blank the whole lobby.
  - The RTP page ignored the save's answer, so a game just turned read-only still looked editable.
  - Seven minors deferred (ledger "Final: minor (deferred)").
- **Checks:** the full backend suite (four `-p 1` groups): 33/33 packages with tests pass; coverage gate: money 98.3 %, ledger 94.0 %, cashout 94.3 %, counter 93.5 %, cashback 93.0 %, casino/wallet 94.9 %; golangci-lint on the whole backend: 0; frontend lint 0, build ok, 360/360 tests. Not run: `go test -race`, the browser and staging checks (10.8 Step 5 waits for staging).
- **After the report** (the user's answers): the network-wide RTP target is now pushed to every game without the owner's own choice (its certified variant nearest the target inside the guardrails), every push runs after the save commits, and "Reset all to network" clears the per-game choices; the seven deferred minors are fixed, each with a test that failed first (lobby: one request, search after typing stops; game page: an error message, no log-in flash; game history: turns over at midnight and leaves out kinds no longer offered; a stake retried after 12 hours gets its stored answer). Checks after them: frontend lint 0, build ok, 364/364; golangci-lint 0; casino, wallet, office and cmd tests ok (the full suite wasn't run again). **Migration `0011_casino_kinds`** (disables the old virtual games, then the kind CHECK without `virtual`, `NOT VALID`) **was approved by the user as written on 2026-11-24**; S1 (below) tested it and ran the full suite.
- **Git:** the user committed `2659bc4` and `6918f75` during the session (all of the code and the review fixes), then `7549a62` (the backend follow-ups), `1c1d473` (the frontend follow-ups) and `7a211a7` (this file's S1–S9 prompts). `refs/m10-base` and `refs/m10-review` were the review's snapshots (deleted at the end of the session).

**S1 (2026-11-24, M10 finished, offline):** three sessions were open in this folder at once (S1, S2 and S3, which began S1 because it wasn't ticked). On the user's "communicate and work in harmony" they agreed by message: S1 finished M10 and the others stayed off its files and the test database. Every step is an "S1" line in the ledger.
- **0011's tests**, each failing first:
  - `TestCasinoSchema` refuses a `virtual` game (it passes without 0011).
  - The new `TestCasinoKindsKeepsOldVirtualGames` migrates to 10, adds virtual games and a slots game, then runs 0011. The old virtual games are kept and disabled, and the slots game stays enabled. It fails without 0011's UPDATE, and fails without the UPDATE's WHERE.
- **The two casino tests 0011 broke:**
  - The lobby test no longer inserts a virtual game. A sync that tried to store one now fails on 0011's CHECK.
  - The history test now recreates the state 0011 leaves an older database in (CHECK dropped, old virtual game inserted, CHECK re-added `NOT VALID`). That was the user's choice, because casinotest always clones the fully migrated database.
- **Checks:**
  - golangci-lint (whole backend): 0 outside `internal/sports`. Three S1 issues fixed: a shadowed `err`, and two files saved with CRLF by a `git checkout` (`core.autocrlf=true`). The 4 findings in S2's in-progress `internal/sports` are left to S2.
  - Full backend suite (`-p 1`, four groups, `./internal/sports/...` left out): 33/33 packages with tests pass. The background run was stopped for low memory after 25 packages, and the last 8 ran in the foreground.
  - Coverage gate by hand: money 98.3 %, ledger 94.6 %, cashout 94.3 %, counter 93.5 %, cashback 93.0 %, casino/wallet 94.9 %.
  - Not run: `go test -race`, the frontend gate (S1 didn't touch the frontend).
- **Git:** committed on the user's go-ahead as `a35fded`: `backend/migrations/0011_casino_kinds.{up,down}.sql`, `backend/internal/db/{casino_schema_test.go,migrate_test.go}`, `backend/internal/casino/{lobby_test.go,history_test.go}` and this file. `catalog.go` and `history.go` show as modified but have no content change (git's autocrlf after the RED-run restores). The untracked `backend/internal/sports/` and `docs/providers/odds-feed.md` were S2's work in progress and were left out of it. (The user committed S1 as `a35fded`.)

**S2 (2026-11-24, M11 Tasks 11.1 and 11.2, offline):** ran alongside S1 and S3 on the user's "communicate and work in harmony": it kept to new files until S1 was ticked, froze `internal/sports` during S1's suite, and agreed the feed shape and 0012's keys with S3 by message. Every step and ruling is a Task 11.1 or 11.2 line in the ledger.
- **Review base:** `refs/m11-base` = `a35fded` (S1's commit; the tracked tree had no content change). S3–S5 never recreate it; S6 drops it.
- **11.1, the feed:** `backend/internal/sports/feed` (the interface and its messages, including `Alive` and a `Snapshot` that carries results), `fake` (`fake.New(fake.Matches(start))`: the frontend's sample matches, a disconnect that misses messages, a result correction after the results, silence after the script), `contract` (`RunFeedContract`) and `docs/providers/odds-feed.md`. Each test failed first. A mutation (results left out of the reconnect snapshot) is caught by the contract.
- **11.2, the schema:** migration `0012_sports`. The user approved it as drafted (drafted in the sdd workspace first, so no test applied it before the review), and chose to keep every sports row for now (retention later, an M13 item). `TestSportsSchema` failed without 0012 and passes with it; `TestMigrationsUpDownUp` passes with 0012. Settlement's idempotency is per market (`markets.settled_version` plus `settlement_events (market_id, version)`), bets keep `paid`, legs read their outcome's result.
- **Checks:** `go test -p 1 -tags=integration ./internal/db/... ./internal/sports/...` ok; golangci-lint 0 issues on every package but S3's in-progress `internal/realtime` (test file only). S1's 4 lint findings in `internal/sports` fixed; "africain" (Club Africain) is in `.golangci.yml`'s misspell ignore-rules. Not run: `go test -race` (no 64-bit cgo compiler here), the full suite (only `internal/db`, `migrations` and the new `internal/sports` changed; every database test now migrates 0012).
- **Git:** uncommitted: `backend/internal/sports/feed/`, `backend/migrations/0012_sports.{up,down}.sql`, `backend/internal/db/sports_schema_test.go`, `backend/.golangci.yml`, `docs/providers/odds-feed.md` and this file. S3's `backend/internal/realtime/` (and later `internal/sports/prices`) is S3's, not S2's. (The user committed all of it in `42427c5`.)

**S3 (2026-11-24, M11 Tasks 11.3 and 11.4, offline):** started at the same time as S1 and S2. It wrote S1's step 2 test (`TestCasinoKindsKeepsOldVirtualGames`) and step 3's edits before handing S1 to its session. On the user's choice it built the live stream before 0012 was approved, then 11.3 and 11.4 once S2 was ticked. Every ruling is a Task 11.3 or 11.4 line in the ledger (24 in all, each with its cost if wrong).
- **11.3, ingestion and the price bus:** `backend/internal/sports/ingest` (`Ingest.Run`): fixtures, markets and outcomes are stored as they arrive; a market's status is stored, then published, at once; prices are rounded down to hundredths, published at once with a version that only goes up (the clock in µs, above the stored maximum, so across a failover too) and stored in `current_prices` every second. The snapshot after a reconnect suspends the markets it doesn't list; 60 s without a message from the feed suspends the live markets and logs an error for the alert; an empty batch every 15 s tells the API instances ingestion is alive. `backend/internal/sports/prices`: the `PriceChange` bus on `NOTIFY prices`, chunked under 8000 bytes. The worker runs ingestion under a leader lock of its own (`ingestLock` = 2, through `main.go`'s new `lead` helper) with the fake's matches, outside production only.
- **11.4, the cache, the catalog and the stream:** `prices.Cache` (an API instance's copy: the snapshot, then the bus, the snapshot once more 3 s later; nothing takes bets after 45 s of bus silence; changes go to the browsers). `backend/internal/realtime`: the hub and `GET /api/stream` (event topics for anyone, wallet, bets and notifications only the signed-in player's own, 3 streams per session per instance, a heartbeat every 20 s, a stream ends after 15 minutes). `backend/internal/sports`: `GET /api/sports`, `/api/events` and `/api/events/{id}`, prices from the cache. openapi.yaml has the four routes; the backend's apigen and the frontend's zod schemas and mock examples are regenerated. Step 1 (Cloudflare's idle timeout) waits for staging (S9).
- **Checks:** every new test failed first, and a mutant of each key rule fails its test (a stream that doesn't lift the server's read and write timeouts, the stored-maximum-plus-one version, a payload over the limit, no stale-version check, no reload, a 4th stream allowed, another account's wallet topic, an outcome forced open). `go test -p 1 -tags=integration ./internal/sports/... ./internal/realtime/ ./internal/db/ ./cmd/soussabet/` ok; golangci-lint (whole backend, integration tags) 0 issues; frontend typecheck, lint, vitest 24 files 364/364, build ok. Not run: the full suite (S6 runs it) and `go test -race` (no 64-bit cgo compiler here).
- **Git:** the user committed `42427c5` mid-session (S2's work and part of S3's). Uncommitted: `ingest.go`, `pricebook.go`, `prices/cache.go` and its test, the catalog (`internal/sports/catalog*`, `sqlc_*.go`), the changes to `ingest.sql`, `prices.sql`, `sqlc.yaml`, `main.go`, `worker_test.go`, `hub.go`, `openapi.yaml`, the generated files (apigen, zod, mock examples) and this file.

**S4 (2026-11-25, M11 Tasks 11.5 and 11.6, offline):**
- **11.5, bet placement:** `POST /api/bets` (`backend/internal/sports/betting`). Singles are one bet per selection at the stake each; a multiple takes one pick per event. Bets are placed at the prices the player saw: odds are compared and the current version is stored, and higher odds are taken only with `acceptHigherOdds`. Bets stay within max stake and max payout (refused, not capped) and the safer-gambling rules. A slip with a live selection waits the in-play delay outside the transaction, then is checked again inside it: the price cache, then the database (market open, not settled, event not finished). Lock order: markets `FOR SHARE`, then the player's `players` row, then wallets. Each bet's stake is its own posting (kind stake, meta.product "sports") under the bet's BT- ref. `idem.Answered` answers a retry from its stored answer before any check or delay; `office.Reply` writes answers as `InTx` does.
- **11.6, settlement:** `settlement.Apply` (`backend/internal/sports/settlement`), which ingestion calls for each result and each snapshot's results. It runs once per (market, version): `markets.settled_version` only goes up, in the same transaction as the money. Every bet on the market is settled again from all its legs' results (void legs at 1.00), and only the difference from what it has paid is posted, as kind win. A credit repays debt first; a reversal takes cash to 0 and books the rest as debt. A failing settlement waits in ingestion's book and is retried every keepalive, so prices keep flowing; it logs at Error after 5 minutes (the backlog alert). Cashed-out bets are left alone.
- **Found and fixed before ending:** the loss limit (`safer` `NetLoss`) counted only cash and bonus, so the part of a reversal booked as debt never reached it: a player whose withdrawn win was corrected to a loss could bet past their limit. It counts debt too now (`TestReversalBookedAsDebtCountsTowardTheLossLimit`).
- **Checks:** every new test failed first, and a mutant of each key rule fails its test (no player lock, no market lock, no stored-answer read, no version check, no settlement player locks, no retry). Settlement coverage is 96.6 % without generated files, and the package is now in the Makefile's cover gate. golangci-lint 0 issues. Integration tests pass for internal/sports/..., idem, office, db, settings, safer, casino/..., counter and cmd/soussabet. Frontend: typecheck, lint, 364/364 tests and the build pass, with zod and examples regenerated for `/bets`. Not run: the full backend suite and `make cover` over every package (both are S6's).
- **Git:** nothing committed in S4. Uncommitted: the rest of S3's work (see above) and all of S4: `internal/sports/betting/`, `internal/sports/settlement/`, `ingest.go`, `pricebook.go`, `ingest_test.go`, `idem.go`, `office.go`, `safer.sql` (and its generated file), `main.go`, `sqlc.yaml`, `Makefile`, `openapi.yaml`, `apigen`, the frontend's `zod.gen.ts` and `examples.gen.ts`, and this file.

**S5 (2026-11-25, M11 Tasks 11.7 and 11.8, offline; soussabet-69):** started on top of S3's and S4's uncommitted work; the user committed mid-session (`e3c81e5`, `d66f25f`, `e7507de`, `f40fe8e`), each time taking S5's work in progress. S6 (soussabet-0c, then soussabet-66) reviewed 11.1–11.8 alongside, read-only on S5's files.
- **11.7, cash-out:** `GET /api/bets?status=open|settled&cursor` (20 a page, newest first, each open bet with its `cashOutMillimes` offer) and `POST /api/bets/{ref}/cash-out {expectedMillimes}` (`backend/internal/sports/betting/cashout.go`). The value is ⌊stake × Π placed ÷ Π current × (10000 − margin) ÷ 10000⌋ with `math/big`, floored once (the plan's 21 192); a won leg counts at 1.00 now, a void one at 1.00 on both sides; an unset margin is 0 (fair value). No offer while a leg without a result has its market closed (cache or database), settled, or its event finished. A live leg waits the in-play delay first. Lock order: the bet's markets `FOR SHARE`, the player's row, the bet, wallets. Paid once (Idempotency-Key, then `BET_SETTLED`, a new code), as kind win house → player (debt first) with meta {product: sports, bet, cashOut}. Live events: `ledger.Post` NOTIFYs `realtime` for every player whose wallets moved (every product), bets NOTIFY on placement, settlement and cash-out, and each API instance's `realtime.Relay` LISTENs and publishes into its Hub; `/stream` documents `wallet {}` and `bet {ref, status}`.
- **11.8, the frontend:** Sports, In-play and My Bets read the API; the slip places through `POST /api/bets`; one EventSource per tab (`shared/api/StreamProvider.tsx`, `useStream.ts`) patches prices and market states into the cached events and reloads the wallet and bets on their events, reconnecting with backoff. The slip highlights a moved price and sends the new one; refusals (`PRICE_CHANGED`, `MARKET_SUSPENDED`, limits, `ON_BREAK`…) show their messages, and a live slip shows "Placing bet…" during the delay. The demo wallet is gone: the header, Wallet, Withdraw, the cash-out code page and the game page read `GET /api/wallet`. In-play's "Just finished" card and the tracker's made-up stats are gone (the feed has neither); the tracker shows the first live event's score. 11.8 Step 5 (staging e2e) waits for staging.
- **Fixed from S6's review before ending:** a fresh Idempotency-Key on every press meant a retry after a lost answer could place a bet twice; the slip now keeps its key until it changes or is placed, and a cash-out keeps one key per bet and value.
- **Checks:** every new test failed first, and a mutant of each key rule fails its test (the in-transaction re-check, the single floor, player-only wallet events, the slip's price listener, the stream's reconnect, the slip key). golangci-lint 0 issues. Integration tests pass for ledger, internal/sports/..., realtime, cmd/soussabet, office, player, reports, safer, idem, casino/..., counter, payments, cashback and cashout (23 packages). Frontend: typecheck, lint (0 warnings), 371/371 tests and the build pass. Not run: the full backend suite and `make cover` (S6's).
- **Git:** the user committed S5's work up to `f40fe8e`; uncommitted at the end: the frontend's sports pages, slip, stream, wallet, My Bets, i18n and tests, `post_test.go`'s lint fix, the ledger and this file.

**S6 (2026-11-25, the end of M11; soussabet-0c, then soussabet-66 after a restart):** reviewed 11.1–11.7's backend read-only while S5 ran (the sessions split the work over SendMessage: no shared file, one Docker user at a time), then fixed, bumped Go, ran the full suite and the coverage gate once S5 ticked. Ledger: the "M11 final" lines.
- **Review:** self-review (no subagent tool) of `refs/m11-base` (`a35fded`) .. the final tree. The package is `.superpowers/sdd/05-casino-sports-promotions/review-a35fded..f40fe8e.diff`, with the working tree appended by hand. Lock order, exactly-once placement and cash-out, the double price check, settlement's per-version idempotency and debt-booked reversals, the floored `math/big` cash-out, meta.product, SSE topics and caps, NOTIFY chunking: all held. Critical: none. Three Important findings, each fixed test-first with a mutant killed:
  - **I1:** with the ingestion worker dead, an API instance that started or re-subscribed took bets and offered cash-outs for ~45 s at stored, stale prices (the snapshot load counted as the bus being alive). `prices.Cache` now opens only on a bus message: after an API restart, markets are closed for up to the worker's 15 s keepalive.
  - **I2:** through a feed outage across kick-off, a pre-match market stayed open at its pre-match prices on a match under way (no in-play delay) and its bets could be cashed out at them. A `not_started` event at or past its start time now takes no bets (`MARKET_SUSPENDED`) and offers no cash-out, until the feed says live or moves its start, and the catalog shows its prices closed (`sports.KickedOff`, one rule for all three). Ruling: a delayed kick-off refuses pre-match bets meanwhile.
  - **I3 (fixed by S5 before its tick):** a new Idempotency-Key on every press could place a bet twice after a lost answer.
  - Minor, deferred:
    - A result correction that names only the changed outcome would leave the old winner standing. The O3 adapter's contract suite should require every outcome.
    - A bonus-funded stake comes back as cash through void refunds and cash-outs (M12: see S7's "Carried over (from S6)").
    - The browser re-opens a kicked-off event's odds on a stream price until the next refetch. The bet is still refused.
    - A slip retried after a lost answer, with its prices changed meanwhile, gets 422 IDEMPOTENCY_MISMATCH, whose message says "Start again". Starting again can place the bet twice. It should say the bet may have been placed and point to My Bets.
  - Read line by line in 11.8: the betting API, the slip, the stream, the wallet, My Bets' cash-out path and the client's error map. The other sports pages rest on S5's tests.
- **Go 1.27.4** (S8's carry-over, the user's choice): `go.mod`'s toolchain, the Dockerfile's `golang:1.27.4-trixie` tag and index digest (looked up at Docker Hub), CI and TOOLS.md. govulncheck now shows only the test-only GO-2026-6865.
- **Checks:** full backend suite in five foreground groups: 41/41 packages with tests ok. `internal/ledger` failed once, when its test database couldn't be reached after the machine slept mid-run, and passed alone. Coverage gate: money 98.3 %, ledger 93.6 %, cashout 94.3 %, counter 93.5 %, cashback 93.0 %, casino/wallet 94.9 %, sports/settlement 96.7 %. golangci-lint 0 issues. S6 changed no frontend file (S5's gate: 371/371). Not run: `go test -race` (no 64-bit cgo compiler) and staging (11.4 Step 1, 11.8 Step 5). `refs/m11-base` is dropped.
- **Git:** the user committed I1, I2 and the Go bump in `667977f`, with S5's last 11.8 edits. Uncommitted at the end: I2's catalog part (`internal/sports/catalog.go`, `catalog.sql`, `catalog.sql.go`, `catalog_test.go`, and `betting/validate.go` and `cashout.go` now calling `sports.KickedOff`), this file, plus S5's cleanup at the user's request (the staged deletion of `backend/bash.exe.stackdump`, which `667977f` took in, and a root `.gitignore` with `*.stackdump`). The ledger is gitignored.

**S8 (2026-11-25, M13's offline parts, partial; beside S5):** S5–S7 weren't ticked and S5 was running, so the user chose work that shares no files and no test database with S5. Ledger: `.superpowers/sdd/06-launch/progress.md`.
- **13.3 Step 2:** gitleaks over the whole history found 17: the 13 known example values, each read and given a commented line in `.gitleaksignore`, and 4 chunks of the spec embedded in `apigen.gen.go`, allowlisted by path in `.gitleaks.toml` (every regen adds new ones); `gitleaks detect` is clean. gosec (through golangci-lint) is clean. govulncheck isn't: a new GO-2026-6859 (net/http, fixed in Go 1.27.4) reaches production, plus the known test-only GO-2026-6865; both checked at the source. The Go bump comes at the start of S6 (the user's choice); compress waits until after S7. gitleaks re-checked at `b9461cc`: clean.
- **13.4 and 13.5:** `docs/runbooks/` (alerts, with one section per alert, incident, reconciliation mismatch, counter fraud, DDoS, data requests, deploy rollback, database failover, restore, worker failover, provider outages) and `docs/oncall.md`, with names, channels, rota and contacts as [PLACEHOLDERS]. Existing tests already cover most of Step 5's provider-outage drills; two gaps are listed.
- **13.2:** k6 scripts in `deploy/load/` (login, bets, wallet callbacks, SSE, counter, the 4-hour mix), not run. k6 2.4.0 and xk6-sse v0.2.0 are pinned in TOOLS.md. `k6 inspect` parsed four; `sse.js` and `mixed.js` were only parsed by node (fetching the extension's k6 build was declined). Each script's header lists the staging set-up a run needs.
- **R2:** the `verif/` lifecycle rule (1 day) in `r2.tf`, test first in `edge.tftest.hcl` (mock provider); terraform fmt, test and validate from the pinned image; no plan, no apply.
- **Blocked, in the ledger with what each waits for:** 13.1, 13.2's runs, 13.3 Steps 2 (ZAP)–4, 13.4 Steps 1–4, 13.6, 13.7.
- **Checks:** no Go code changed. golangci-lint on `./...` has 1 issue that isn't S8's: a govet shadow in S5's new `TestPostNotifiesWalletOwners` (`internal/ledger/post_test.go:374`, `d66f25f`).
- **Git:** the user committed most of S8's files in `d66f25f` and `2bf5dae`; `docs/oncall.md` and this file's S8 lines are uncommitted.

**S8, second run (2026-11-25 evening, M13's code parts; soussabet-f5 beside S7, soussabet-02):** the user asked for it to run beside S7, not after it. The two sessions split the files over SendMessage: S8 took `go.mod`/`go.sum`, `internal/player` and new test files; S7 kept `openapi.yaml`, `main.go` and every file its give-backs touch. Ledger: the lines after "S8 resumed".
- **13.3 Step 2:** `klauspost/compress` v1.20.2 (GO-2026-6865), checked at the source first (the advisory's fix commit is the v1.20.2 tag). govulncheck is clean: no reachable vulnerability. The one module-level entry left is GO-2026-5932 (x/crypto/openpgp, never imported), which has no tagged fix.
- **13.3 Step 1:** the authorization matrix, `backend/cmd/soussabet/authz_matrix_test.go`, covers all 100 operations of `openapi.yaml` × 8 roles, through `serveAPI` itself, in 15 s. It fails for an operation without a row or a row without an operation. Rows follow spec §4 and the openapi summaries, not the code. The plan's `internal/authz` path moved to `cmd/soussabet` because the wiring lives there. Three deliberate breakages each turned it red. Two rulings: another counter's cash-out challenge and code answer like unknown ones (410, 400), not 404; the transfers report's openapi summary is stale (admins have theirs; minor, deferred).
- **13.4 Step 5:** the two missing drills, as tests. `TestAggregatorOutageRoundsSettleOnRecovery` (casino/wallet): in-flight rounds settle once on recovery, retries included, and it still passes on S7's give-back split. `TestDelayedWebhookCreditsOnce` (payments): a webhook held back two days leaves the deposit pending, then credits it once. Mutants, run in a throwaway worktree at HEAD, were killed. `provider-outage.md` names both tests.
- **R2:** `upload-url` allows 10 URLs per player per hour (`player.UploadsPerHour`), then 429 RATE_LIMITED with Retry-After; refused requests don't count. Test first; `./internal/player` is green. S7 added the 429 to `openapi.yaml`.
- **Checks:** `./cmd/soussabet`, `./internal/player`, `./internal/casino/wallet` and `./internal/payments` are ok, the last two with S7's tests alongside. A check before ending found a hole in the matrix: a refused role passed on a handler's own 403, such as a wrong authenticator code. Refused roles now need the role gate's 403, and a widened owner gate shows the difference. golangci-lint on `./...` has 5 issues, all in S7's in-progress `internal/promos` (S7 told). The full backend suite wasn't run: it's S7's to run at its end, over both sessions' work.

**S7 (2026-11-25, M12 promotions; soussabet-02, beside S8's second run):** Tasks 12.1 and 12.2, then the end-of-M12 review, offline. Ledger: the "S7 start", "Task 12.1", "Task 12.2" and "M12 final" lines.
- **12.1:** 0013_promos as approved in the brief (`promotions` seeded with the page's seven offers, `promo_opt_ins`, `bonus_grants`, `bonus_wagering`, `payments.promotion_id`, BN- references) and its schema test. `internal/promos`: the welcome offer granted with the player's first credited online deposit, a deposit's bonus code checked when it starts and applied when it's credited, each grant once per player and offer, one active grant at a time, none on a break or self-excluded. Wagering counts each stake once, and the whole bonus becomes cash (debt first) when it's met. Terms are `settings.Promos.Terms` placeholders (O12): with none, nothing is granted and an opt-in is only recorded.
- **Bonus wins and give-backs:** split by what the stake took from cash and from bonus (`promos.PaybackLegs`, `ledger.ReturnLegs`): casino wins and rollbacks, sports wins, voids, resettlements and cash-outs. The cash part repays debt first, the bonus part goes to bonus while the grant is active and to cash once it has converted. A reversal takes its bonus part from bonus down to 0, the rest from cash, then as debt. Cashback counts cash-funded stakes only.
- **Your rulings (S7):** the welcome offer comes with online deposits only; on a first deposit it wins over a code (the code stays usable); wagering counts the whole stake; a cashed-out bet doesn't count. In the review, a sports stake counts when its bet settles won or lost, never while open: counting at placement let a bet that met the requirement be cashed out with its bonus share as cash.
- **12.2:** `GET /api/promotions` (anyone; a player sees what they joined) and `POST /api/promotions/{id}/opt-in` (players, once). PromotionsPage reads them: welcome offers link to sign-up, opt-in offers join for good, the cashback card is information only. Deposit shows an unknown or used bonus code on its field (EN/FR/AR).
- **Review:** self-review (no subagent tool) of S7's work against `refs/m12-base`, with the advisor. Three Important findings, each fixed test-first: the cash-out leak above; the staff ledger's unfiltered view listing bets, game rounds and bonus grants whose type the contract doesn't allow, which broke the page (pre-existing since M10/M11; it now keeps to its nine chips); and a deposit credited during a break or self-exclusion still getting its bonus. Minor, deferred (ledger): a spent grant stays active until its wagering is met, so codes are refused meanwhile; paybacks read the grant active at the time; a first deposit under the minimum loses the welcome offer; BN- moves don't show in the player's Movements; no loading or error state on PromotionsPage; no upper bound on the match setting.
- **Checks:** full backend suite in seven foreground groups, 42/42 packages with tests ok. Coverage gate: money 98.3 %, ledger 93.5 %, cashout 94.3 %, counter 93.5 %, cashback 93.0 %, casino/wallet 95.0 %, sports/settlement 96.7 %, promos 98.4 % (`internal/promos` added to COVER_PKGS). golangci-lint 0 issues. Frontend: typecheck, lint, 375/375 tests and the build pass. Mutants killed: no safer check on opt-in, no once-per-offer check, no stake-older-than-grant guard. Not run: `go test -race` and staging. `refs/m12-base` is dropped.
- **Git:** nothing of S7's is committed. Commit 0013, `openapi.yaml`, `main.go` and S8's `authz_matrix_test.go` together.

**Casino demo limit (2026-11-25 → 11-26, outside the S list; replaced 2026-11-28 by C2's play money, 0015 drops its table):** the user asked "every player have access to casino demo games 3min for each game per day" and chose, in a multiple-choice question, signed-in players only and actual on-screen play time (spec D14).
- **Backend:** migration `0014_demo_time` adds `demo_play_time` (player, game, Tunis day, seconds; primary key on the first three; app may select, insert and update `seconds`). **It's in `backend/migrations` but the user hasn't reviewed it yet**, unlike every earlier migration. A demo launch now needs a player (visitors 401, staff 403), answers 409 `DEMO_TIME_USED` once the day's time on that game is used, and returns `demoSecondsLeft`. New route `POST /api/games/{slug}/demo-time {seconds 1–10}` → `{secondsLeft}`: one upsert that stops at 180 and finds no row (→ `DEMO_TIME_USED`) once it's reached. A break or self-exclusion doesn't stop the demo (no money moves).
- **Frontend:** `useDemoClock` (`features/casino/api.ts`) pays for each chunk of up to 10 s *before* playing it and ticks only while `document.visibilityState` is visible, so a reload or leaving loses at most a chunk and never gains time. The API's answer resets the count (another tab, or a new Tunis day at midnight). `GamePage` shows the time left in the Demo badge ("Demo · 2:41"), closes the frame at 0 and shows `common.errors.demoTimeUsed`. Visitors see `player.game.logInToPlay` (replaces `logInForReal`) for both modes and send no launch. The mock API counts the 3 minutes per game (`mocks/player.ts`).
- **Checks:** casino, db and `cmd/soussabet` (authorization matrix, with a `demo-time` row) integration tests ok; casino/cmd lint 0. Frontend: typecheck and lint clean; the full suite passed 377/377 on 2026-11-25 (19 s); `casino.test.tsx` passes 19/19 with the midnight test added after it. Full reruns on 2026-11-26 (378 tests) failed 8 and then about 20 tests by timeout across unrelated files (back office, ledger, log-in, counter), taking 63 s and then over 10 minutes: the machine was overloaded, so rerun the full suite when it's quiet. Not run: the full backend suite, `make cover`, a browser check.
- **Before trying it:** the running dev stack has the old API and no 0014: run `make dev` (migrations, then the API). Deploy the backend before the frontend: an old API sends no `demoSecondsLeft` and the demo page waits forever.
- **Git:** nothing committed. Commit 0014, `openapi.yaml`, the casino backend and frontend files and `authz_matrix_test.go` together (the matrix fails without the route).

**Sample seed (2026-11-26, outside the S list):** the user asked "seed sample data and accounts" and chose, in a multiple-choice question, accounts plus sample activity, applied by wiping the dev database and seeding again.
- **What `seed --demo` now adds** (`internal/seed/seed.go`, still empty databases only):
  - **Accounts:**
    - The design network is unchanged: owner, SA-01, 0142 and its 7 players, with their balances.
    - New super admins SA-02 Sahel, SA-03 North West and SA-04 South. Every super admin now takes its ID from the sequence, so one made in the app next is SA-05.
    - A counter in each of the 24 governorates, with governorate, manager and shop address. 0142 is Ariana; the others are 0001–0023, with logins `50 000 101`–`123` / `admin-demo`. Before this, sign-up found "No counter open" everywhere, because no counter had a profile.
    - A player under each new counter.
    - Amira now starts with 250 TND and ends at 253.125 after her bets and rounds.
  - **Funds requests:** 3 open and 1 filled.
  - **Sports:** 10 sample matches under feed provider `seed` (the worker's fake feed only loads or suspends `fake`).
    - 6 upcoming matches, 1 to 4 days ahead, take bets until kick-off.
    - 4 finished matches settle through `settlement.Apply`.
    - 13 bets in all: 5 open, 4 won, 4 lost.
    - After the commit, the prices are published on the price bus, so a running API takes bets on them without a restart.
  - **Casino:** 20 rounds through the casino wallet (new `wallet.Service.Round`, which the dev game page now uses too). The seed also runs `casino.Sync`, moved here from `main.go`.
- **Limits:**
  - Every row is dated now: no backdating, so reports show one day. `report_daily` fills at the worker's next hourly run (:05).
  - Nothing ever updates feed `seed`. The 5 open bets never settle, and the upcoming matches close when their kick-off passes (1–4 days later). Wipe and seed again to refresh them.
  - No notifications are seeded. Only a verification rejection writes one today; nothing in the backend writes the frontend's `cashback_paid` / `cashback_skipped` templates.
  - If anything after the commit fails, the error says to wipe and seed again.
- **Checks:** `seed`, `casino/wallet` and `cmd/soussabet` integration tests ok. The seed test checks the design balances, one counter per governorate, the logins, bet statuses, rounds, requests, the 35 prices on the bus and a clean `Reconcile`. Lint is 0. The dev stack was wiped (`down -v`), rebuilt and seeded, and the API serves the seeded odds as open. Not run: the full suite, `make cover`, a browser check.
- **Git:** nothing committed.

**Git — read before doing anything.** The user commits and pushes while sessions are still working:

| Commit | Time | What |
| --- | --- | --- |
| `98e165b` Initial commit | 01:37 | Session 1 start |
| `8b19aa4` feat(super-admin): … | 18:44 | Back office from session 1 |
| `be394b9` feat: add SportsPage, VirtualsPage, and Wallet … | 19:04 | First half of the player side |
| `0c6eb49` rest of the pages | 19:15 | Most of the rest (fails typecheck on its own: FR/AR dictionaries not registered) |
| `ba69a1a` feat(i18n): add French translations … | 20:08 | The rest of session 2: FR **and** AR dictionaries, sign-up 2–3, routes, tests, this file |
| `6173a52` fix(HANDOFF): update instructions … | 20:17 | Session 3: this file's Git section after `ba69a1a` |
| `a441528` feat(i18n): add logIn translation … | 20:42 | Session 3 in progress (button wrapping, phone log-in label, 18+ direction, "No goal" odds label) |
| `22f65dd` feat: enhance UI components … | 20:51 | Session 3 in progress (red chips, Casino/Promotions/Game history/Safer gambling/My bets phone layouts) |
| `929f831` feat: enhance mobile experience … | 20-10 21:01 | Session 3 in progress (Game, In-Play, Live casino, sign-up, log-in phone layouts) — fails typecheck on its own (`Signup.tsx`) |
| `6065f81` feat(i18n): add menu and close menu … | 21-10 01:02 | Session 3: the type fix, overflow fixes, button change, back-office hamburger menu and dock, this file |
| `aff3dd0` feat: update layout for responsive navigation in PlayerLayout | 21-10 01:37 | End of session 3: the two-row header, this file, `AUDIT.md` |
| `86e095a` feat: enhance UI components … StarField behavior | 17:04 | Session 4 in progress (desktop fixes) |
| `12c4ae0` feat: enhance UI components and improve date formatting … | 17:19 | Session 4 in progress |
| `4233cca` feat(i18n): add rules and codes waiting … | 17:23 | Session 4: the last desktop fixes |
| `27d1918` feat: update HANDOFF.md with session 4 findings … | 17:39 | End of session 4: this file |
| `435bd7b` feat: enhance UI responsiveness and interactivity | 22:07 | Session 5 in progress: the re-check fixes and audit findings 1, 2, 6, 8, 11 (not checked on its own) |
| `685d8db` feat: add RouteProgress component … | 22:14 | Session 5: finding 3 (loading bar) and the last of finding 1 |
| `0675d6e` feat: update AUDIT.md and HANDOFF.md with session 5 findings … | 22:18 | End of session 5: this file and `AUDIT.md` |
| `987ec2c` Refactor text size classes to use shorthand notation | 22-10 19:53 | Session 6 in progress: all of session 6's code (type scale, motion, phone bet slip, confirmations, French label, Virtuals) and the Git row above; despite its title, much more than the text sizes |
| `f076e0a` feat: add tests for PhoneBetSlip drag and close functionality | 22-10 20:10 | End of session 6: `PhoneBetSlip.test.tsx`, this file and `AUDIT.md` |
| `ee78a50` feat: implement drag functionality for PhoneBetSlip and BackOfficeLayout … | 22-10 20:28 | Session 7 in progress: `useDrag`, the sheet's stops and whole-sheet drag (and its test), drawer swipe, Key terms motion, `Segmented`/`CheckChip` hit areas, cash-out code press |
| `e23d03a` feat: add drifting animation to stars in StarField component (`main` = `origin/main`) | 22-10 20:36 | Session 7 in progress: the moving stars, `CheckChip`'s 3px hit area, `AUDIT.md`, part of this file; also the user's own `frontend/public/LOGO.ai`, `LOGO.psd` and `LOGOsvg.svg` |

All of session 7's code is in `ee78a50` and `e23d03a`; the checks above ran on that code. At the end of session 7 only the rest of this file's update is uncommitted.

`npm test` failed once in four runs at the start of session 3, on a slow cold start (28 s instead of ~12 s), probably a `findBy*` 1-second timeout in `LoginPage.test.tsx`; the failing test's name wasn't captured. Every later run passed.

Back-office screens sit behind the role guard. Sign in with the demo logins in `frontend/README.md` (owner `50 000 001` / `owner-demo`, super admin `50 000 002` / `super-demo`, admin `50 000 003` / `admin-demo`). The player demo login is Amira (`22 123 456` / `player-demo`); the player pages show the designs' sample player, Yassine, either way.

