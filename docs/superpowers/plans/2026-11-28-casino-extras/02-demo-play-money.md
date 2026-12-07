# Piece 2 — Demo play money, 100 TND a day — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. (This user: executing-plans, inline, no subagents.)

> **After execution (2026-11-29):** Task 2.1's `maximum: 100000` on the two demo balance fields was a bug: wins take
> play money above 100 TND, and the frontend enforces response limits. Both are `Millimes`. Don't copy that line.
> Status: fixed 2026-11-29 (HANDOFF.md, C2's note). The demo badge now lies over the game (the user's choice).

**Goal:** A signed-in player plays demo games on 100 TND of play money per Tunis day, moved by the aggregator's
normal wallet calls, which never touch real money. This replaces 0014's 3 minutes per game.

**Architecture:** A demo launch is a normal launch token marked `game_launches.demo`. The aggregator gets a
**real-mode** launch with that token. In `casino/wallet`, every call that finds a demo session goes to `demo.go`:
balance, debit, credit and rollback move only `demo_wallets` (one row per player and Tunis day) and remember each
transaction ID in `demo_wallet_txns`, with the same replay rules as `casino_wallet_txns`. The game page drops its
clock. In demo it shows the play-money balance, read from `GET /api/me/demo-balance` every 5 s.

**Tech Stack:** Go + pgx + sqlc (`make gen` = `CGO_ENABLED=0 go generate ./...`), oapi-codegen (`internal/apigen`),
PostgreSQL via testcontainers; React 19 + TanStack Query + zod (`npm run gen:api`), Vitest + MSW, i18next EN/FR/AR.

**Spec:** `docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md` §2 and its Anti-goals.
Builder's choices that differ from the spec's wording (the user approves them at the plan's stop):
- The balance route is `GET /api/me/demo-balance`, not `/api/games/demo-balance`. `/me/*` is the house convention
  for a player's own data. Also, the mock API's `/api/games/:slug` handler would answer `/api/games/demo-balance`
  first, with a 404.
- The game's mode lives in the URL (`/games/<slug>?mode=demo`) instead of GamePage's state, so the site's top bar
  (`PlayerLayout`, desktop) can see it. In demo, the desktop top bar and the phone's game header (GamePage's own)
  both show "Demo balance" with the play money instead of the real balance (the user's choice, 2026-11-28). The game
  frame's mode badge shows it too, where the timer was.

## Global Constraints

- Money is integer millimes (`money.Millimes`, int64). A day's play money is `casino.DemoDaily = 100_000`, in the
  code only (the spec's non-goal: no owner setting for it).
- The day is the Tunis day of the wallet call (`casino.Today(s.Now())`). A round that crosses midnight settles into
  the new day's balance.
- A demo wallet call never writes `ledger_txns`/`ledger_entries`, `wallets`, `game_rounds` or `casino_wallet_txns`,
  and never calls `safer`, `promos`, cashback or (C3) the jackpot. It reads `casino_wallet_txns` once, for one case:
  a demo debit refuses its ID when it's already a tombstone there (Task 2.2).
- A demo session takes the player's lock (`LockPlayer`) first, as every real call does, so the per-player lock
  order stays the same.
- Migration 0015 is drafted below and **not written to `migrations/` until the user approves it**: every
  integration test applies whatever is in that folder.
- Every new screen string in EN, FR and AR; deleted strings go from all three.
- After an `openapi.yaml` change: `cd backend && CGO_ENABLED=0 go generate ./...`, `cd frontend && npm run gen:api`.
- Tests run `CGO_ENABLED=0 go test -tags=integration` without `-race` (C1's ruling: this machine's gcc is 32-bit).
- Claude doesn't commit. Tasks 2.1 and 2.2 are one change for the user's commit: between them, a demo launch's
  wallet calls would move real money.

## Review Focus

1. A player runs out of play money mid-session. A debit past the balance (even 1 millime past) is INSUFFICIENT_FUNDS
   and stores nothing. A debit equal to the balance leaves 0. The next Tunis day starts at 100 000 again. Test in
   Task 2.2.
2. The aggregator retries a demo debit, credit or rollback, possibly after Tunis midnight. It gets the stored
   `balance_after` and nothing moves again. The same ID with other content is CONFLICT TXN_MISMATCH. Test in Task 2.2.
3. A rollback whose token names no session, for a demo debit, in both orders. If the debit came first, it's given
   back in play money only. If the rollback came first, the late demo debit is refused, whichever table holds the
   tombstone. Test in Task 2.2.
4. Two games open at once in demo share one balance: it is per player and day, not per game as 0014 was. Test in
   Task 2.2.
5. A player on a break, self-excluded, or at their loss limit still plays demo. Their demo stakes don't count toward
   the loss limit, a bonus's wagering, or cashback. Test in Task 2.2.

---

## Migration 0015 (draft, for the user's schema review)

`backend/migrations/0015_demo_money.up.sql`:

```sql
-- 0015 demo play money (casino extras, piece 2): a signed-in player gets 100 TND of play money per Tunis day for
-- demo games, in place of 0014's 3 minutes per game. A demo launch is a launch token marked demo; the aggregator
-- sees a normal real-mode game, and its wallet calls for that token move only demo_wallets, never the ledger,
-- game_rounds or casino_wallet_txns (internal/casino/wallet/demo.go).
DROP TABLE demo_play_time;

ALTER TABLE game_launches ADD COLUMN demo boolean NOT NULL DEFAULT false;

-- A player's play money on a Tunis day. The row is made at 100 000 millimes (casino.DemoDaily, in the code) the
-- first time the day's balance moves; until then the day's balance is the full amount.
CREATE TABLE demo_wallets (
    player_id bigint NOT NULL REFERENCES accounts (id),
    day       date   NOT NULL,                       -- Tunis day
    balance   bigint NOT NULL CHECK (balance >= 0),  -- millimes of play money
    PRIMARY KEY (player_id, day)
);

-- Every demo wallet call that must be remembered, as casino_wallet_txns keeps the real ones: a retried transaction
-- ID answers its stored balance_after; a rollback that arrives before its debit leaves a tombstone under the debit's
-- ID. No ledger transaction: amount is the play money moved, and a rollback's amount is 0 when it gave nothing back.
CREATE TABLE demo_wallet_txns (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider        text        NOT NULL,
    provider_txn_id text        NOT NULL,
    type            text        NOT NULL CHECK (type IN ('debit', 'credit', 'rollback')),
    tombstone       boolean     NOT NULL DEFAULT false,
    player_id       bigint      REFERENCES accounts (id),
    round_id        text,
    amount          bigint      NOT NULL CHECK (amount >= 0),  -- millimes of play money
    ref_txn_id      text,                                      -- a rollback's debit
    balance_after   bigint,                                    -- the answer: the day's play money after it
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_txn_id),
    CONSTRAINT demo_wallet_txns_tombstone CHECK (NOT tombstone
        OR (type = 'debit' AND amount = 0 AND player_id IS NULL AND round_id IS NULL AND balance_after IS NULL)),
    CONSTRAINT demo_wallet_txns_player CHECK (tombstone OR type = 'rollback' OR (player_id IS NOT NULL AND round_id IS NOT NULL)),
    CONSTRAINT demo_wallet_txns_ref CHECK ((type = 'rollback') = (ref_txn_id IS NOT NULL)),
    CONSTRAINT demo_wallet_txns_debit CHECK (tombstone OR type <> 'debit' OR amount > 0)
);
-- A credit looks up its round's stakes; a debit is given back at most once.
CREATE INDEX demo_wallet_txns_round ON demo_wallet_txns (provider, round_id, player_id);
CREATE UNIQUE INDEX demo_wallet_txns_one_rollback ON demo_wallet_txns (provider, ref_txn_id)
    WHERE type = 'rollback' AND amount > 0;

GRANT SELECT, INSERT ON demo_wallets TO app;
GRANT UPDATE (balance) ON demo_wallets TO app;
GRANT SELECT, INSERT ON demo_wallet_txns TO app;
```

`backend/migrations/0015_demo_money.down.sql` (puts 0014 back as it was, empty, so up → down → up and 0014's own
down still work):

```sql
-- Reverses 0015: play money goes, 0014's demo time comes back empty.
DROP TABLE demo_wallet_txns, demo_wallets;
ALTER TABLE game_launches DROP COLUMN demo;

CREATE TABLE demo_play_time (
    player_id bigint NOT NULL REFERENCES accounts (id),
    game_id   bigint NOT NULL REFERENCES games (id),
    day       date   NOT NULL,  -- Tunis day
    seconds   int    NOT NULL CHECK (seconds > 0),
    PRIMARY KEY (player_id, game_id, day)
);
GRANT SELECT, INSERT ON demo_play_time TO app;
GRANT UPDATE (seconds) ON demo_play_time TO app;
```

Schema notes for the review:
- `demo_wallets` has no UPDATE on `player_id`/`day` and no DELETE; the app only adds rows and moves `balance`.
- `demo_wallet_txns` is insert-only for the app, as `casino_wallet_txns` is.
- Both tables grow with demo play (a row per demo call, a row per player and day). There's no pruning in this
  piece; Task 2.4 records it in "Known shortcuts and risks".
- The FKs reference `accounts (id)`, as 0014 and `game_launches` do.

---

### Task 2.1: Migration 0015, demo launch on play money, the balance route (backend)

**Files:**
- Create: `backend/migrations/0015_demo_money.up.sql`, `0015_demo_money.down.sql` (the approved draft above)
- Create: `backend/internal/db/demo_schema_test.go`
- Modify: `backend/internal/casino/casino.sql`: delete `DemoSecondsUsed` and `ChargeDemoSeconds`; `InsertLaunch` takes `demo`; add `DemoBalance`. Then `make gen`.
- Modify: `backend/internal/casino/launch.go`: delete `demoLimit`, `demoChunk`, `errDemoTimeUsed`, `demoTime` and `launchDemo`. One launch path for both modes. Export `Today`. Add `DemoDaily` and `demoBalance`.
- Modify: `backend/internal/casino/service.go` (drop the `demo-time` route, add `GET /api/me/demo-balance`) and `aggregator.go` (the `LaunchRequest` comment: the aggregator always gets a token)
- Modify: `backend/api/openapi.yaml`: rewrite `/games/{slug}/launch`, delete `/games/{slug}/demo-time`, add `/me/demo-balance`. Regenerate apigen and the frontend's zod/examples.
- Modify: `backend/cmd/soussabet/authz_matrix_test.go` (drop the `demo-time` row, add `GET /me/demo-balance`)
- Test: `backend/internal/casino/launch_test.go`, `contract_test.go`, `backend/internal/db/demo_schema_test.go`

**Interfaces:**
- Produces: `const casino.DemoDaily money.Millimes = 100_000`; `func casino.Today(now time.Time) time.Time` (the
  renamed `today`).
- Produces (sqlc, `casino` package):
  `InsertLaunch(ctx, InsertLaunchParams{TokenHash, PlayerID, GameID, CreatedAt, ExpiresAt, Demo bool})` and
  `DemoBalance(ctx, DemoBalanceParams{PlayerID int64, Day time.Time, Daily int64}) (int64, error)`.
  Task 2.2's wallet calls `casino.New(tx).DemoBalance`.
- Produces: `POST /api/games/{slug}/launch {mode, language}` → 200 `{url}` (real) or `{url, demoBalanceMillimes}` (demo).
  Both modes insert a launch token (`demo` = mode is demo) and ask the aggregator with `Mode: ModeReal` and the token.
  Demo skips `safer.CheckAt`. Errors: 400 VALIDATION, 401, 403 (staff; ON_BREAK/SELF_EXCLUDED for real only), 404, 503.
  No more 409.
- Produces: `GET /api/me/demo-balance` (player) → 200 `{"balanceMillimes": int64}`: today's play money.

```sql
-- name: DemoBalance :one
-- A player's play money on a Tunis day: the full day's amount until the day's first demo stake makes the row.
SELECT coalesce((SELECT balance FROM demo_wallets WHERE player_id = @player_id AND day = @day), @daily::bigint)::bigint AS balance;
```

- [ ] **Step 0: The user has approved 0015.** Write the two files exactly as approved.

- [ ] **Step 1: Write the failing tests**
  - `internal/db/demo_schema_test.go` `TestDemoMoneySchema` (style of `TestCasinoSchema`, `dbtest.New` + `dbtest.AsApp`):
    - `demo_play_time` is gone (`to_regclass('demo_play_time') IS NULL`).
    - A `game_launches` insert without `demo` reads `false`.
    - As app: insert a `demo_wallets` row at 100 000, then `UPDATE … SET balance = 0` works; `balance = -1` → 23514;
      `UPDATE … SET day = …` and `DELETE` → 42501.
    - `demo_wallet_txns` as app: a debit with player and round works.
      - Each of these → 23514: a debit of 0; a tombstone with a player; a rollback without `ref_txn_id`; a credit
        without `round_id`.
      - A second row with the same `(provider, provider_txn_id)` → 23505.
      - Two rollbacks with `amount > 0` for one `ref_txn_id` → 23505; a second rollback with `amount = 0` is fine.
      - `UPDATE`/`DELETE` → 42501.
  - `launch_test.go`:
    - Replace `TestDemoNeedsAPlayer` with `TestDemoLaunchOnPlayMoney`.
      - Yassine's demo launch of `crash-kennel` (`language: ar`) → 200. The URL's query has `mode` = `real`, a
        non-empty `token`, `lang` `ar` and `return` `/games/crash-kennel`. `demoBalanceMillimes` = 100000.
      - `SELECT count(*) FROM game_launches WHERE player_id = $1 AND demo` = 1.
      - Keep the old test's checks on visitors, the owner, bad bodies and unknown or disabled games.
    - Replace `TestDemoTimePerGameAndDay` with `TestDemoBalanceRoute`.
      - `GET /api/me/demo-balance` as Yassine → 200 `balanceMillimes` 100000.
      - After `INSERT INTO demo_wallets VALUES (Yassine, <Tunis today>, 42000)`, the route and a demo launch both
        answer 42000, and Nour's route answers 100000.
      - After `w.Clock.Add(24 * time.Hour)`, Yassine's answer is 100000.
      - A visitor gets 401 UNAUTHENTICATED; the owner gets 403.
    - In `TestRealLaunchChecksSafer`, keep the demo launch on a break → 200 (after the token count), and also
      assert its answer carries `demoBalanceMillimes` 100000.
    - In `TestLaunchTokenSingleUseShortLived`, assert that a real launch's answer has no `demoBalanceMillimes` key
      and that its `game_launches.demo` is false.
  - `contract_test.go`:
    - Remove the `demo-time` calls and the `UPDATE demo_play_time` line.
    - Add `c("GET", "/me/demo-balance", …)` for Yassine (200), a visitor (401) and the admin (403).
  - `authz_matrix_test.go`: replace the `POST /games/{slug}/demo-time` row with
    `"GET /me/demo-balance": {allow: players, call: get("/me/demo-balance")}`.

- [ ] **Step 2: Run them to see them fail**
  Run: `cd backend && CGO_ENABLED=0 go test -tags=integration ./internal/db/ -run DemoMoney && CGO_ENABLED=0 go test -tags=integration ./internal/casino/ -run 'Launch|Demo|Contract'`
  Expected: FAIL (the 0015 tables exist but the launch still answers `demoSecondsLeft` with no token, and there's no
  balance route).

- [ ] **Step 3: Implement**
  - `launch`: after the game lookup and `RequireRole(Player)`:
    - Real only: run `safer.CheckAt`, as `launchReal` does today.
    - Both modes: `crypto.NewToken`, then `InsertLaunch{…, Demo: in.Mode == ModeDemo}`, then
      `req.Mode, req.Token = ModeReal, token`, then `s.open`.
    - Demo also answers `demoBalanceMillimes` from
      `DemoBalance{actor, Today(s.Now()), int64(DemoDaily)}`.
    - `launchReal`/`launchDemo` merge into this one path.
  - `demoBalance` handler: `office.WriteJSON(w, map[string]int64{"balanceMillimes": …})`.
  - openapi:
    - Launch summary: "Both modes make a single-use launch token. Demo plays on the player's play money (100 TND
      per Tunis day, `demoBalanceMillimes`), which moves no real money, so a break or self-exclusion doesn't stop
      it. Real money needs safer gambling … (as today)".
    - Response property `demoBalanceMillimes: { type: integer, minimum: 0, maximum: 100000, description: Demo only }`.
    - Example `{ url: "/api/dev/games/fake-bulldog-bonanza?lang=en&mode=real&return=%2Fgames%2Fbulldog-bonanza&token=[token]", demoBalanceMillimes: 100000 }`.
    - Delete the launch's `409`.
    - Add `/me/demo-balance` with operationId `getDemoBalance`: 200 `{balanceMillimes}`, example `100000`, plus
      401 and 403.
  - Regenerate: `go generate ./...`, `npm run gen:api`.

- [ ] **Step 4: Run**
  Run: `cd backend && go build ./... && CGO_ENABLED=0 go test -tags=integration ./internal/db/ ./internal/casino/ ./internal/seed/ && CGO_ENABLED=0 go test -tags=integration ./cmd/soussabet/ -run Authorization`
  Expected: PASS.

- [ ] **Step 5: Checkpoint**: list the changed files for the user.

### Task 2.2: Demo wallet calls move only play money (backend)

**Files:**
- Create: `backend/internal/casino/wallet/demo.go`
- Modify: `backend/internal/casino/wallet/wallet.sql`:
  - `Authenticate` returns `l.demo`; `Session` selects `l.demo`.
  - Add `OpenDemoWallet`, `MoveDemo`, `DemoStoredTxn`, `InsertDemoTxn`, `DemoRound`, `DemoRolledBack`.
  - Then `make gen`.
- Modify: `backend/internal/casino/wallet/wallet.go` (`authenticate`: demo → the demo balance)
- Modify: `backend/internal/casino/wallet/ops.go`:
  - `balance`, `debit`, `credit` and `rollback` branch on `sess.Demo` right after the session lookup.
  - A `rollback` without a session first looks for its debit in `demo_wallet_txns`.
  - `inTx` also runs again on a 23505 from `demo_wallet_txns`.
- Modify: `backend/internal/casino/wallet/devgame.go`: drop the template's `Demo` branch and the `mode` checks. The
  page always authenticates, shows the balance and the win/lose buttons; a demo launch is real mode at the fake.
- Test: `backend/internal/casino/wallet/demo_test.go`, `wallet_test.go` (`TestDevGamePage`)

**Interfaces:**
- Consumes: Task 2.1's `casino.DemoDaily`, `casino.Today`, `casino.New(tx).DemoBalance`, and the demo launch (URL
  token, `game_launches.demo`).
- Produces (in `demo.go`, each runs inside the caller's `inTx`, except `demoBalance`):
  `func (s *Service) demoBalance(ctx context.Context, q casino.DBTX, player int64) (answer, error)`,
  `func (s *Service) demoDebit(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64) (answer, error)`,
  `func (s *Service) demoCredit(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64) (answer, error)`,
  `func (s *Service) demoRollback(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64) (answer, error)`
  (`player` 0 = unknown, as the real rollback has it). Plus
  `var errDemoShort = httpx.Problem{409, "INSUFFICIENT_FUNDS", …, Details: {"wallet": "demo"}}`.

Queries (`wallet.sql`):

```sql
-- name: OpenDemoWallet :exec
-- The day's play money, made at the full amount the first time it moves (INSERT only: no lock, no write if it's there).
INSERT INTO demo_wallets (player_id, day, balance) VALUES (@player_id, @day, @daily) ON CONFLICT DO NOTHING;

-- name: MoveDemo :one
-- Adds delta to the day's play money; no row when a stake (negative delta) is more than the balance.
UPDATE demo_wallets SET balance = balance + @delta WHERE player_id = @player_id AND day = @day AND balance + @delta >= 0
RETURNING balance;

-- name: DemoStoredTxn :one
SELECT type, tombstone, player_id, round_id, amount, ref_txn_id, balance_after
FROM demo_wallet_txns WHERE provider = @provider AND provider_txn_id = @txn_id;

-- name: InsertDemoTxn :exec
INSERT INTO demo_wallet_txns (provider, provider_txn_id, type, tombstone, player_id, round_id, amount, ref_txn_id, balance_after)
VALUES (@provider, @txn_id, @type, @tombstone, sqlc.narg(player_id), sqlc.narg(round_id), @amount, sqlc.narg(ref_txn_id), sqlc.narg(balance_after));

-- name: DemoRound :one
-- A player's demo round: its stakes not given back, and whether a credit settled it.
SELECT count(*) FILTER (WHERE d.type = 'debit' AND NOT EXISTS (
           SELECT 1 FROM demo_wallet_txns r WHERE r.provider = d.provider AND r.ref_txn_id = d.provider_txn_id
             AND r.type = 'rollback' AND r.amount > 0))::int AS stakes,
       count(*) FILTER (WHERE d.type = 'credit')::int AS credits
FROM demo_wallet_txns d WHERE d.provider = @provider AND d.round_id = @round_id AND d.player_id = @player_id::bigint;

-- name: DemoRolledBack :one
SELECT EXISTS (SELECT 1 FROM demo_wallet_txns WHERE provider = @provider AND ref_txn_id = @debit_txn_id
               AND type = 'rollback' AND amount > 0);
```

How each demo call goes, after `LockPlayer(player)` (when the player is known):
- **Replay:** `DemoStoredTxn(c.TxnID)` found → `replayed(storedRow(d), c, player)`.
  `storedRow` copies the seven shared fields into a `StoredTxnRow` (no `LedgerTxnID`), so the real replay rules
  apply unchanged.
- **Debit:**
  1. Replay.
  2. The real `s.stored(c.TxnID)` is a tombstone → `conflict("TXN_CANCELLED")`. This is the only read of
     `casino_wallet_txns`.
  3. Past `sessionTTL` → `errToken`.
  4. `OpenDemoWallet` + `MoveDemo(-amount)`; no row → `errDemoShort`.
  5. Record with that balance and the round.
- **Credit:**
  1. Replay.
  2. `DemoRound(c.RoundID).Stakes == 0` → `errRound`.
  3. Amount > 0 → `OpenDemoWallet` + `MoveDemo(+amount)`.
  4. Record with the balance and the round.
- **Rollback (demo session):**
  1. Replay.
  2. `DemoStoredTxn(c.RefTxnID)` not found → insert a demo tombstone, then record 0.
  3. A tombstone, or `DemoRolledBack` true → record 0.
  4. Not a debit, or another player's → `TXN_MISMATCH`.
  5. `DemoRound(debit round).Credits > 0` → `conflict("ROUND_SETTLED")`.
  6. Else `MoveDemo(+debit amount)` into today's row, and record `amount` = the debit's amount.
- **Rollback without a session** (in `ops.go`, before the real path): `DemoStoredTxn(c.RefTxnID)` found →
  `LockPlayer(*d.PlayerID)` when it isn't a tombstone, then `demoRollback(…, player)`.
  Found in neither table → the real path's tombstone in `casino_wallet_txns` (it can't be told apart; the real
  wallet's protection wins, and step 2 of a demo debit honours it).
- **Record:** `InsertDemoTxn` with `balance_after` = the balance after the move, or `demoBalance` when nothing
  moved and the player is known. Answer `{balanceMillimes: balance_after}`.

- [ ] **Step 1: Write the failing tests** in `demo_test.go`:
  - Add `sitDemo(w, p, slug) table`: the `sit` helper with a demo launch. POST launch `{mode: "demo", language: "fr"}`,
    read the URL's `token`, authenticate.

```go
// TestDemoAuthenticatesOnPlayMoney: the aggregator's first read of a demo session is the play money, not cash + bonus.
func TestDemoAuthenticatesOnPlayMoney(t *testing.T) {
	// give Yassine 50_000 cash; a demo launch's authenticate → 200 balanceMillimes 100000; balance call → 100000.
}

// TestDemoNeverTouchesRealMoney is the Anti-goal: a demo debit, credit and rollback (and a loss) move play money only.
func TestDemoNeverTouchesRealMoney(t *testing.T) {
	// give cash 50_000 and grantBonus(w, Yassine, 20_000, 100_000) (bonus_test.go); sitDemo; debit d-1 r-1 10_000 → 90000;
	// credit c-1 r-1 25_000 → 115000; debit d-2 r-2 5_000 → 110000; rollback rb-2 d-2 → 115000; debit d-3 r-3 1_000 + credit c-3 r-3 0.
	// Then: count(ledger_txns) and count(ledger_entries) unchanged from before sitDemo; count(game_rounds) = 0;
	// count(casino_wallet_txns) = 0; cash 50_000 and bonus 20_000 unchanged; the bonus's wagered amount unchanged
	// (promos table as bonus_test.go reads it); GET /api/me/game-rounds → no items; demo_wallets row 114000.
}

func TestDemoDebitPastPlayMoneyRefused(t *testing.T) {
	// sitDemo; debit 100_000 → 200 balance 0; debit d-2 1 → 409 INSUFFICIENT_FUNDS (details.wallet "demo");
	// no demo_wallet_txns row for d-2; demo_wallets balance 0.
}

func TestDemoBalancePerPlayerAndDay(t *testing.T) {
	// sitDemo on bulldog-bonanza and on crash-kennel for Yassine: debit 30_000 on the first → the second's balance
	// call answers 70000 and GET /api/me/demo-balance answers 70000; Nour's demo session answers 100000.
	// w.Clock.Add(24h): a new launch's balance → 100000; GET /api/me/demo-balance → 100000.
}

func TestDemoRoundAcrossMidnight(t *testing.T) {
	// set the clock to 23:59:50 Tunis; sitDemo; debit d-1 r-1 40_000 → 60000; Clock.Add(20s);
	// credit c-1 r-1 10_000 → 110000 (the new day's 100000 + 10000); retry d-1 → 60000 (stored), nothing moves.
}

func TestDemoRetriesAnswerStored(t *testing.T) {
	// debit d-1 r-1 10_000 → 90000; credit c-1 r-1 5_000 → 95000; debit d-2 r-2 10_000 → 85000; rollback rb-2 d-2 → 95000;
	// each sent again → the same balance; demo_wallets 95000. d-1 with 20_000 → 409 CONFLICT TXN_MISMATCH; c-1 as a debit → TXN_MISMATCH.
}

func TestDemoRollbackRules(t *testing.T) {
	// rollback rb-1 for unseen d-1 → 200, then debit d-1 → 409 CONFLICT TXN_CANCELLED;
	// debit d-2 r-2 + credit c-2 r-2 0 then rollback rb-2 d-2 → 409 ROUND_SETTLED; credit on a round with no stake → 404 ROUND_NOT_FOUND;
	// rollback rb-3 of d-3 twice under two IDs → given back once (balance up once).
}

func TestDemoRollbackWithoutSession(t *testing.T) {
	// lost := table{token: "no-such-session"}; debit d-1 (demo) then lost.rollback rb-1 d-1 → 100000, demo row back to 100000,
	// count(casino_wallet_txns) = 0. lost.rollback rb-2 for unseen d-2 (tombstone lands in casino_wallet_txns), then the demo
	// session's debit d-2 → 409 TXN_CANCELLED and the play money is unchanged.
}

func TestDemoIgnoresSaferGambling(t *testing.T) {
	// Yassine: safer_settings loss limit 'day' 20000; sitDemo; debit 50_000 → 200 (over the limit, play money);
	// then a real sit + real debit of 15_000 → 200 (demo stakes don't count toward the loss). Nour with break_until
	// next week: sitDemo + debit → 200. A third player self-excluded: same.
}
```

  - `wallet_test.go` `TestDevGamePage`: replace the anonymous `mode=demo` page check with a demo launch as Yassine.
    Its page shows `100.000`; `play("win")` gives `101.000` on the page; Yassine's cash is unchanged.
  - `TestRealLaunchUnchanged` isn't needed: Task 2.1's tests and the existing real wallet tests run unchanged.

- [ ] **Step 2: Run them to see them fail**
  Run: `cd backend && CGO_ENABLED=0 go test -tags=integration ./internal/casino/wallet/ -run 'Demo|DevGamePage'`
  Expected: FAIL (a demo session's calls move cash and write `ledger_txns`).

- [ ] **Step 3: Implement** the queries, `demo.go`, the branches in `ops.go`/`wallet.go` and the dev page above.
  Regenerate with `make gen`.

- [ ] **Step 4: Run**
  Run: `cd backend && go build ./... && CGO_ENABLED=0 go test -tags=integration ./internal/casino/... ./internal/seed/ ./internal/safer/ ./internal/promos/`
  Expected: PASS, every real wallet test unchanged.

- [ ] **Step 5: Checkpoint.**

### Task 2.3: Game page on play money (frontend)

**Files:**
- Modify: `frontend/src/features/casino/api.ts`: delete `useDemoClock` and the `zChargeDemoTimeResponse` import; add
  `useDemoBalance`.
- Modify: `frontend/src/routes/player/GamePage.tsx`:
  - The mode comes from `useSearchParams`: `mode=demo` or real when absent. The Segmented control sets it with
    `{replace: true}` (Demo → `?mode=demo`, Real → no param).
  - No clock: `frameUrl = launch.data?.url`, and `refusal` is signed-out or `launch.error` only.
  - The badge reads `Demo · <balance>` in demo.
  - The phone header in demo shows `player.game.demoBalance` and the demo balance.
- Modify: `frontend/src/layouts/PlayerLayout.tsx`: when `inGame` and the search has `mode=demo`, its `balance`
  element shows `player.game.demoBalance` and `useDemoBalance` instead of `player.shell.balance` and the wallet.
- Modify: `frontend/src/shared/api/client.ts` (delete `DEMO_TIME_USED`), `frontend/src/mocks/player.ts` (delete
  `demoUsed` and the `demo-time` handler; `GET /me/demo-balance` is answered by the examples loop)
- Modify: `frontend/src/i18n/{en,fr,ar}/common.ts` (delete `errors.demoTimeUsed`) and `{en,fr,ar}/player.ts` (add
  `game.demoBalance`: EN "Demo balance", FR "Solde démo", AR "رصيد التجربة")
- Test: `frontend/src/routes/player/casino.test.tsx`

**Interfaces:**
- Consumes: Task 2.1's `zLaunchGameResponse` (`demoBalanceMillimes?`) and `zGetDemoBalanceResponse`
  (`{balanceMillimes}`), as regenerated.
- Produces: `useDemoBalance(enabled: boolean)`: `useQuery`, key `['me', 'demo-balance']`, `refetchInterval: 5_000`,
  `GET /me/demo-balance`.
  - GamePage enables it in demo once the launch succeeded, and shows the launch's `demoBalanceMillimes` until the
    first answer.
  - PlayerLayout enables it in demo for a signed-in player; the two share the query by its key.
  - The page's unmount effect already invalidates every `['me', …]` query.

- [ ] **Step 1: Write the failing tests** in `casino.test.tsx`:
  - Delete the three timer tests and the `DEMO_TIME_USED` one.
  - In "opens the game in the provider's frame…", the demo mock answers `demoBalanceMillimes: 100000`.
  - `shows the play money, not the real balance, in demo`:
    - Launch mocks: real → `{url: '…?mode=real'}`; demo → `{url: '…?mode=real&token=t', demoBalanceMillimes: 100000}`.
    - `GET /api/me/demo-balance` → `{balanceMillimes: 98500}`.
    - After clicking Demo, the URL has `?mode=demo`. The badge reads `Demo · 98.500 TND` (in the format
      `f.amount(…, {cents: true})` gives).
    - The phone header and the desktop top bar both show `Demo balance` with 98.500, and neither shows the real
      wallet balance's text.
    - Opening `/games/bulldog-bonanza?mode=demo` directly starts in demo.
  - `refreshes the play money while the game is open`: fake `setInterval`; the balance mock answers 100000, then
    95000; after advancing 5 s the badge shows the new amount.
  - `real money shows the real balance and never asks for play money`: in real mode the header label is `Balance`,
    and no request reaches `/api/me/demo-balance`.

- [ ] **Step 2: Run to see them fail**
  Run: `cd frontend && npx vitest run src/routes/player/casino.test.tsx`
  Expected: FAIL.

- [ ] **Step 3: Implement** the page, hook, mocks and strings above. `npm run gen:api` is already done in Task 2.1.

- [ ] **Step 4: Run**
  Run: `cd frontend && npm run lint && npm run typecheck && npx vitest run src/routes/player src/features/casino src/shared/api`
  Expected: PASS.

- [ ] **Step 5: Checkpoint.**

### Task 2.4: Self-review, full suite, browser check, docs

**Files:**
- Modify:
  - `docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md` (status: piece 2 done; the two
    builder's choices)
  - `docs/superpowers/specs/2026-10-31-backend-description.md` §5.13 (demo: a token marked demo; play money per
    player and Tunis day; the demo tables; nothing real touched)
  - `HANDOFF.md`:
    - Tick C2 and add the session note.
    - "Known shortcuts and risks": the provider must OK play money (O4) before launch; demo tables are never pruned.
    - Under C3: "Carried over: the jackpot skips demo sessions (`sess.Demo`)".
  - `docs/superpowers/plans/2026-11-28-casino-extras/00-index.md` (piece 2 done)
  - the memory file

- [ ] **Step 1: Self-review** against superpowers:requesting-code-review's `code-reviewer.md`, on
  `git diff <the ledger's base>` and the new files.
  - Look hardest at the Global Constraints' "never touches" list: grep `demo.go` for `ledger.`, `promos.`,
    `safer.`, `AddStake`, `InsertTxn(`.
  - Critical/Important findings get one fix pass, test first. Minor ones go to the ledger as "Final: minor (deferred)".
- [ ] **Step 2: Full suite**, in package groups, logged to files:
  `cd backend && go build ./... && golangci-lint run --build-tags=integration ./... && CGO_ENABLED=0 go test -p 1 -tags=integration ./...`,
  then `cd frontend && npm run lint && npm run typecheck && npm test`.
  Expected: all PASS.
- [ ] **Step 3: Cover**: `make cover` by hand for `./internal/casino/wallet/` (and the other gated packages).
  Expected: ≥ 90 %.
- [ ] **Step 4: Browser check** on the Docker stack (`docker compose -f deploy/compose/dev.yml --profile stack up -d --build`,
  http://localhost:8000, a demo player login from `frontend/README.md`):
  - Open a slot and choose Demo. The fake's page shows `100.000`; Stake and win → `101.000`; the badge follows
    within 5 s.
  - The top bar shows "Demo balance" while in demo. Back on Real, it shows the real balance, unchanged.
  - Real mode on the same game still plays on cash.
- [ ] **Step 5: Docs and memory** as listed above. Then the ledger's last line, and stop for the user (no commit,
  no C3).
