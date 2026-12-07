# C — 100,000 TND Monthly Maximum Winnings Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each player is paid at most 100,000 TND of gross winnings per Tunis calendar month; a win past it is cut to
what's left (and the player is told), and real-money play pauses until the 1st.

**Architecture:** A per-player monthly counter (`monthly_payouts`) is read and raised in each payout's own transaction,
after the player's row lock every money path already takes, through one small package `internal/maxwin`. The pause
rides on `safer.CheckAt` (the one check bet placement, real-money launch and casino debits already call). Sports bets
and casino rounds keep the part not paid; the API and the player site show it.

**Tech Stack:** Go + sqlc + pgx, PostgreSQL migration 0019, openapi → zod/mocks, React 19 + i18next (EN/FR/AR), Vitest +
MSW.

**Spec:** `docs/superpowers/specs/2026-12-05-player-site-refresh-design.md` § C.

## Global Constraints

- Cap: **100,000.000 TND = 100,000,000 millimes** per player per Tunis calendar month; one Go constant
  `maxwin.Cap`; the footer keeps its own `maxWinnings = 100_000` (`frontend/src/layouts/PlayerLayout.tsx:38`).
  *shortcut: not an owner setting.*
- Counts (gross): sports returns of **won** bets as paid, sports cash-outs, real-money casino and live casino win
  credits (cash + bonus parts), jackpot prizes. Never counted, never cut: void refunds, casino rollbacks, cashback,
  bonus conversions, transfers, deposits, demo play. (The spec's "half-won legs": results here are only won, lost
  and void, `settlement/rules.go`; nothing to add.)
- Month = the Tunis calendar month (`Africa/Tunis`, `internal/tunis`); the pause ends on the 1st at 00:00 Tunis.
- Codes: `409 MAX_WINNINGS` (details `leftMillimes`) — a bet's possible return or a cash-out passes what's left;
  `409 MONTHLY_MAX_REACHED` (details `until`, RFC 3339 UTC) — real-money bet, launch or casino debit at the cap.
- The counter is only ever changed inside the payout's transaction, after that player's row lock.
- Money in millimes (`money.Millimes`, int64). No subagents; the user commits; never run `npx prettier`; the user
  reviews migration 0019 before it's applied.
- Copy in EN, FR and AR; amounts go through the existing formatter (`useFormat`).

## Review Focus

1. **Two payouts for one player at once** (a market settling while a casino credit lands): both take the player's row
   lock before `maxwin.Pay`, so the counter never passes `Cap` — check every new `Pay` call sits after `LockPlayer` /
   `LockPlayers`.
2. **The month's edge**: a payout at 23:30 UTC on the last day counts in the next Tunis month (Tunis is UTC+1) —
   `TestMonthOf` (Task 1).
3. **A void refund at the cap** still gives the whole stake back and counts nothing — `TestVoidRefundAtCap` (Task 3).
4. **A win taken back in a later month** lowers the month it was paid in, never this month's room —
   `TestTakeBackLowersPaidMonth` (Task 3).
5. **Demo play while paused** still launches and plays — `TestPausedLetsDemoPlay` (Task 2).

## Migration 0019 (for the user's review)

`backend/migrations/0019_monthly_max.up.sql`:

```sql
-- Monthly maximum winnings (spec 2026-12-05 § C): each player's gross payouts per Tunis calendar month, raised in each
-- payout's transaction after the player's row lock; capped at 100,000 TND in internal/maxwin.
CREATE TABLE monthly_payouts (
    player_id bigint NOT NULL REFERENCES accounts (id),
    month     date   NOT NULL CHECK (month = date_trunc('month', month)::date),  -- the month's 1st
    paid      bigint NOT NULL CHECK (paid >= 0),                                -- millimes
    PRIMARY KEY (player_id, month)
);
GRANT SELECT, INSERT ON monthly_payouts TO app;
GRANT UPDATE (paid) ON monthly_payouts TO app;

-- The part of a casino win not paid because of the monthly maximum (win is what was paid).
ALTER TABLE game_rounds ADD COLUMN unpaid bigint NOT NULL DEFAULT 0 CHECK (unpaid >= 0);
GRANT UPDATE (unpaid) ON game_rounds TO app;

-- A won bet's return not paid because of the monthly maximum, and the Tunis month its win was last paid in (a
-- resettlement that takes it back lowers that month).
ALTER TABLE bets
    ADD COLUMN unpaid     bigint NOT NULL DEFAULT 0 CHECK (unpaid >= 0),
    ADD COLUMN paid_month date,
    ADD CONSTRAINT bets_unpaid CHECK (paid + unpaid <= potential_return AND (status = 'won' OR unpaid = 0));
GRANT UPDATE (unpaid, paid_month) ON bets TO app;

-- A credit cut to nothing by the monthly maximum is stored with its amount but moves no money (0010's rule allowed
-- an amount only with a ledger transaction).
ALTER TABLE casino_wallet_txns DROP CONSTRAINT casino_wallet_txns_money,
    ADD CONSTRAINT casino_wallet_txns_money CHECK (tombstone OR (
        ((ledger_txn_id IS NOT NULL) = (amount > 0)
         OR (type = 'credit' AND amount > 0 AND ledger_txn_id IS NULL))  -- cut by the monthly maximum
        AND (type <> 'debit' OR amount > 0)));
```

*Amended during Task 4 (the user's ruling, 2026-12-06): the casino_wallet_txns_money change above.*

`0019_monthly_max.down.sql`:

```sql
ALTER TABLE casino_wallet_txns DROP CONSTRAINT casino_wallet_txns_money,
    ADD CONSTRAINT casino_wallet_txns_money CHECK (tombstone OR ((ledger_txn_id IS NOT NULL) = (amount > 0)
        AND (type <> 'debit' OR amount > 0)));
ALTER TABLE bets DROP CONSTRAINT bets_unpaid, DROP COLUMN paid_month, DROP COLUMN unpaid;
ALTER TABLE game_rounds DROP COLUMN unpaid;
DROP TABLE monthly_payouts;
```

---

### Task 1: Migration 0019, the Tunis month, and `internal/maxwin`

**Files:**
- Create: `backend/migrations/0019_monthly_max.up.sql`, `.down.sql` (as above)
- Modify: `backend/internal/tunis/day.go`, `day_test.go`
- Create: `backend/internal/maxwin/maxwin.go`, `maxwin.sql`, `maxwin_test.go` (+ sqlc output)
- Modify: `backend/sqlc.yaml` (entry for `internal/maxwin`: copy the `internal/safer` entry, add the
  `date → time.Time` override the ledger entry uses)
- Create: `backend/internal/db/maxwin_schema_test.go`

**Interfaces:**
- Produces:
  - `tunis.MonthOf(t time.Time) (first Day, next time.Time)` — the Tunis month holding t: its 1st, and the UTC instant
    of the next month's 1st at 00:00 Tunis.
  - `maxwin.Cap money.Millimes = 100_000_000`
  - `maxwin.Month(now time.Time) time.Time` — the month key: the Tunis month's 1st as `time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)`.
  - `maxwin.Left(ctx, q DBTX, player int64, now time.Time) (money.Millimes, error)` — `Cap` minus this month's count.
  - `maxwin.Pay(ctx, q DBTX, player int64, amount money.Millimes, now time.Time) (money.Millimes, error)` — counts
    `min(amount, Left)` in now's month and returns it. The caller holds the player's row lock.
  - `maxwin.Unpay(ctx, q DBTX, player int64, month time.Time, amount money.Millimes) error` — lowers that month's
    count by amount, not below 0.
  - `maxwin.Paused(ctx, q DBTX, player int64, now time.Time) error` — nil, or `httpx.Problem{Status: 409, Code:
    "MONTHLY_MAX_REACHED", Message: "You've reached this month's maximum winnings.", Details: {"until": next}}`.
  - `maxwin.Over(left money.Millimes) error` — `httpx.Problem{Status: 409, Code: "MAX_WINNINGS", Message: "This could
    win more than you can still win this month.", Details: {"leftMillimes": left}}`.

- [ ] **Step 1: Write the failing tests**

`TestMonthOf` (tunis, plain unit):
- `MonthOf(2026-12-31T23:30:00Z)` → first `{2027, January, 1}`, next `2027-01-31T23:00:00Z`.
- `MonthOf(2026-12-15T10:00:00Z)` → first `{2026, December, 1}`, next `2026-12-31T23:00:00Z`.

`TestMaxwin` (integration, `dbtest`, as the app role):
- `Left` with no row → `100_000_000`.
- `Pay(40_000_000)` → 40,000,000; again → 40,000,000; `Pay(40_000_000)` → `20_000_000`; `Left` → 0; `Pay(1)` → 0.
- `Paused` → `MONTHLY_MAX_REACHED`, `until` = next of `MonthOf(now)`; a `now` in the next month → `Left` = `Cap`,
  `Paused` nil.
- `Unpay(Month(now), 50_000_000)` → `Left` 50,000,000; `Unpay(Month(now), 999_999_999)` → `Left` = `Cap` (floored).
- `Over(7)` is a 409 with `leftMillimes` 7.

`TestMonthlyMaxSchema` (internal/db): a `month` that isn't a 1st is refused; a negative `paid` is refused; the app
can insert and update `paid`; `bets_unpaid` refuses `unpaid > 0` on a lost bet.

- [ ] **Step 2: Run them to see them fail**

Run: `cd backend && go test ./internal/tunis/ && go test -p 1 -tags=integration ./internal/maxwin/ ./internal/db/ -run 'Maxwin|MonthlyMax'`
Expected: FAIL — `MonthOf` undefined, package `maxwin` missing, relation `monthly_payouts` missing.

- [ ] **Step 3: Write 0019 (exactly as above), `MonthOf`, `maxwin.sql` and `maxwin.go`; `CGO_ENABLED=0 go generate ./...`**

Queries: `MonthPaid :one` (coalesce of the row's `paid`, 0), `AddPaid :exec` (insert … `ON CONFLICT (player_id,
month) DO UPDATE SET paid = monthly_payouts.paid + excluded.paid`), `TakePaid :exec` (`greatest(paid - @amount, 0)`).
`Pay` skips the insert when the amount to count is 0.

- [ ] **Step 4: Run them to see them pass**

Same command. Expected: PASS.

- [ ] **Step 5: Leave uncommitted (the user commits)**

---

### Task 2: The pause — refuse real-money play at the cap

**Files:**
- Modify: `backend/internal/safer/rules.go` (`CheckAt`)
- Test: `backend/internal/safer/*_test.go`, the casino launch tests

**Interfaces:**
- Consumes: `maxwin.Paused`.
- Produces: `safer.CheckAt` returns `MONTHLY_MAX_REACHED` for `safer.Bet` and `safer.CasinoDebit`, after
  `SELF_EXCLUDED` / `ON_BREAK` and before the loss limit. Deposits and promotion opt-ins are not paused.

- [ ] **Step 1: Write the failing tests**

- `TestCheckPausesAtMonthlyMax`: with the player's month at `Cap` (row inserted as superuser), `CheckAt` for `Bet`
  and `CasinoDebit` → 409 `MONTHLY_MAX_REACHED`, `until` = the next 1st; `Deposit` and `PromoOptIn` → nil.
- `TestPausedLetsDemoPlay` (casino): at `Cap`, `POST /api/games/{slug}/launch` with mode `real` → 409
  `MONTHLY_MAX_REACHED`; mode `demo` → 200; a demo debit through the fake aggregator succeeds.

- [ ] **Step 2: Run them to see them fail**

Run: `cd backend && go test -p 1 -tags=integration ./internal/safer/ ./internal/casino/ -run 'MonthlyMax|PausedLetsDemo'`
Expected: FAIL — the real launch answers 200, `CheckAt` returns nil.

- [ ] **Step 3: Add the check to `CheckAt`**

One case after the break: for `Bet` or `CasinoDebit`, return `maxwin.Paused(ctx, q, playerID, now)` when it isn't
nil. (`launch.go`, the `ops.go` debit and `place.go` already call `CheckAt` after their demo branch; nothing else
changes.)

- [ ] **Step 4: Run them to see them pass**

Same command, then the whole safer and casino packages. Expected: PASS.

- [ ] **Step 5: Leave uncommitted**

---

### Task 3: Sports — placement, cash-out and settlement under the cap

**Files:**
- Modify: `backend/internal/sports/betting/place.go`, `cashout.go`, `betting.sql` (`MyBets` + `unpaid`; `CashOut`
  sets `paid_month`)
- Modify: `backend/internal/sports/settlement/settle.go`, `settlement.sql` (`BetsToSettle` + `unpaid, paid_month`;
  `SettleBet` sets `unpaid, paid_month`)
- Test: `backend/internal/sports/betting/place_test.go`, `cashout_test.go`, `settlement/settle_test.go`

**Interfaces:**
- Consumes: `maxwin.Left`, `Pay`, `Unpay`, `Month`, `Over`.
- Produces: `betView.UnpaidMillimes money.Millimes` (`json:"unpaidMillimes"`), 0 unless a won bet was cut.

**Settlement rule** (per bet, after `Due`; `was` = what of `b.Paid` counted: `b.Paid` if `b.Status == "won"`, else 0):

| New status | What the bet pays | Counter |
|---|---|---|
| `won`, `due ≥ was` | `paid = was + Pay(due − was)`, `unpaid = due − paid`; `paid_month` = this month when `Pay` added something | raised by what `Pay` added |
| `won`, `due < was` | `paid = due`, `unpaid = 0` | `Unpay(paid_month, was − due)` |
| `void` / `lost` / `open` | `paid = due` (the stake, or 0), `unpaid = 0` | `Unpay(paid_month, was)` |

The ledger posting stays `pay(…)` of the difference from `b.Paid`. Skip a bet only when paid, unpaid and status are
all unchanged. `now` = `time.Now()` in `Apply`.
*shortcut: a bet raised in one month and taken back in a later one lowers only its last `paid_month` (floored at 0);
fine unless results flip across months often.*

- [ ] **Step 1: Write the failing tests** (seed `monthly_payouts` as superuser, after placing)

- `TestPlaceRefusedOverMonthlyMax`: month at 70,000,000; a single of 10,000 TND at 5.00 (return 50,000,000) → 409
  `MAX_WINNINGS`, `leftMillimes` 30,000,000, balance unchanged. At 40,000,000 the same bet is placed.
- `TestCashOutRefusedOverMonthlyMax`: an offer above what's left → 409 `MAX_WINNINGS`; within it → paid, the month's
  count rises by the value, the bet's `paid_month` is this month.
- `TestSettleCapsWin`: placed at 0, month raised to 70,000,000, settled won (return 50,000,000) → paid 30,000,000,
  `unpaidMillimes` 20,000,000 in `GET /api/bets`, status `won`, month at `Cap`.
- `TestTakeBackLowersPaidMonth`: after the capped win, move the bet's `paid_month` and the counter row to the previous
  month (superuser); resettle lost → the previous month drops by 30,000,000, this month has no row, unpaid 0.
- `TestVoidRefundAtCap`: month at `Cap`; a bet settles void → the whole stake comes back, the count stays at `Cap`.

- [ ] **Step 2: Run them to see them fail**

Run: `cd backend && go test -p 1 -tags=integration ./internal/sports/... -run 'MonthlyMax|CapsWin|TakeBack|VoidRefundAtCap'`
Expected: FAIL — placed with 201, settled paying 50,000,000.

- [ ] **Step 3: Implement**

- `placeIn`: after `CheckAt`, `left := maxwin.Left(…, s.Now())`; any bet with `b.ret > left` → `maxwin.Over(left)`
  (per bet, the spec's "a bet whose possible return passes what's left"; settlement cuts the rest).
- `cashOutIn`: after the quote, `value > left` → `Over(left)`; else `Pay(value)` (equals value), store `paid_month`.
- Settlement: the rule above, as `capped(ctx, tx, b, status, due, now) (paid, unpaid money.Millimes, month *time.Time, err error)`
  in `settle.go`.
- `MyBets` → `betView.UnpaidMillimes`.

- [ ] **Step 4: Run them to see them pass**, then `go test -p 1 -tags=integration ./internal/sports/...`. Expected: PASS.

- [ ] **Step 5: Leave uncommitted**

---

### Task 4: Casino — win credits and jackpot prizes under the cap

**Files:**
- Modify: `backend/internal/casino/wallet/ops.go` (`credit`), `wallet.sql` (`AddWin` + `unpaid`), `jackpot.go`
- Modify: `backend/internal/casino/casino.sql` (`Rounds` + `r.unpaid`) and the game-rounds handler's round view
- Test: `backend/internal/casino/wallet/*_test.go`, the game-history test in `backend/internal/casino/`

**Interfaces:**
- Consumes: `maxwin.Pay`.
- Produces: the game-rounds answer's round gains `unpaidMillimes`; the jackpot notification's data is
  `{type, tier, amountMillimes: paid, unpaidMillimes}` (`unpaidMillimes` only when > 0).

- [ ] **Step 1: Write the failing tests**

- `TestCreditCappedAtMonthlyMax`: month at `Cap − 1,000,000`; credit 5,000,000 → success answer, balance +1,000,000,
  the round's win 1,000,000 and `unpaidMillimes` 4,000,000 in game history, month at `Cap`; the same credit retried
  (same txn ID) changes nothing; the next real debit → 409 `MONTHLY_MAX_REACHED`.
- `TestCreditAtCapPaysNothing`: month at `Cap` with a round staked before: credit 2,000,000 → success, no ledger
  posting, unpaid 2,000,000.
- `TestJackpotCappedAtMonthlyMax`: month at `Cap − 10,000`; a 50,000 prize drops → paid 10,000
  (`jackpot_drops.paid`), the notification says `amountMillimes` 10000, `unpaidMillimes` 40000.

- [ ] **Step 2: Run them to see them fail**

Run: `cd backend && go test -p 1 -tags=integration ./internal/casino/... -run 'MonthlyMax|AtCapPays'`
Expected: FAIL — the credit pays 5,000,000.

- [ ] **Step 3: Implement**

- `credit`: `paid := maxwin.Pay(c.Amount, now)`; post only when `paid > 0` (legs for `paid`); `AddWin(Amount: paid,
  Unpaid: c.Amount − paid)`. The replay check above it already stops a retry counting twice.
- `jackpot`: `paid := maxwin.Pay(amount, now)`; post, `SetJackpotPaid` and notify with `paid`. A prize only drops
  inside a debit that passed `CheckAt`, so `paid > 0`.

- [ ] **Step 4: Run them to see them pass**, then `go test -p 1 -tags=integration ./internal/casino/...`. Expected: PASS.

- [ ] **Step 5: Leave uncommitted**

---

### Task 5: The API — wallet month, contract, generated types

**Files:**
- Modify: `backend/internal/player/wallet.go` (`getWallet`), `backend/api/openapi.yaml`
- Regenerate: `backend/internal/apigen`, `frontend/src/shared/api/generated/*` (`npm run gen:api`)
- Test: `backend/internal/player/wallet_test.go`, the contract tests that check answers against openapi

**Interfaces:**
- Produces: `GET /api/wallet` adds required `monthly: {paidMillimes, capMillimes, resetsAt}` (`paid = Cap − Left`,
  `resetsAt` = next of `MonthOf(now)`). Openapi: `Wallet.monthly`; `Bet.unpaidMillimes` and the game round's
  `unpaidMillimes` (required, ≥ 0); `MAX_WINNINGS` and `MONTHLY_MAX_REACHED` in the descriptions of `POST /api/bets`,
  the cash-out, real launches and the problem-code list; examples hold one capped bet (`unpaidMillimes` 20000000) and
  a wallet at `paidMillimes` 62500000.

- [ ] **Step 1: Failing test** — `TestWalletShowsMonthlyPayouts`: month at 62,500,000 → `monthly.paidMillimes`
  62500000, `capMillimes` 100000000, `resetsAt` the next 1st 00:00 Tunis, in UTC.
- [ ] **Step 2: Run** `go test -p 1 -tags=integration ./internal/player/ -run Monthly` → FAIL (no `monthly`).
- [ ] **Step 3: Implement**, update openapi, `CGO_ENABLED=0 go generate ./...`, `cd frontend && npm run gen:api`.
- [ ] **Step 4: Run** `go test -p 1 -tags=integration ./internal/player/ ./internal/casino/contract/ ./cmd/...` → PASS.
- [ ] **Step 5: Leave uncommitted**

---

### Task 6: The player site — show the month, the cut and the pause

**Files:**
- Modify: `frontend/src/shared/api/client.ts` (+ `client.test.ts` `specCodes`), `frontend/src/i18n/{en,fr,ar}/common.ts`
  and `player.ts`
- Modify: `frontend/src/features/player/wallet.ts`, `frontend/src/routes/player/Wallet.tsx` (`WalletHeader`)
- Modify: the bet slip (`frontend/src/features/betting/BetSlip.tsx`), `frontend/src/routes/player/MyBetsPage.tsx`,
  `frontend/src/routes/account/GameHistoryPage.tsx`, `frontend/src/features/casino/JackpotWin.tsx`
- Test: `payments.test.tsx` (wallet), the slip's, My bets', `account.test.tsx` (history), `JackpotWin.test.tsx`

**Interfaces:**
- Consumes: Task 5's generated `zWallet` `monthly`, `unpaidMillimes`.
- Produces: `useWallet()` adds `monthlyPaid`, `monthlyCap`, `monthlyLeft` (TND).

**Copy (EN; FR and AR to match):**
- `common.errors.maxWinnings`: "This could win more than you can still win this month."
- `common.errors.monthlyMaxReached`: "You've reached this month's maximum winnings. Real-money play opens again on the 1st."
- `player.wallet.wonThisMonth`: "Won this month: {{paid}} of {{cap}}"
- `player.slip.canStillWin`: "You can still win {{amount}} this month."
- `player.overMonthlyMax`: "Over monthly maximum: {{amount}}"

- [ ] **Step 1: Failing tests**
  - `errorKey` maps both new codes in EN/FR/AR (add them to `specCodes`).
  - Wallet: "Won this month: 62,500 TND of 100,000 TND" (wallet mock at 62500000).
  - Slip: a return above `monthlyLeft` shows "You can still win 37,500 TND this month."; below it, no line.
  - My bets: the capped bet shows "Over monthly maximum: 20,000 TND"; game history the same for a round with unpaid.
  - Jackpot dialog: a notification with `unpaidMillimes` 40000 shows "Over monthly maximum: 40 TND" under the amount.
  - Game page: a real launch answering 409 `MONTHLY_MAX_REACHED` shows the pause message (the existing refusal path).
- [ ] **Step 2: Run** `cd frontend && npx vitest run` → the new tests FAIL.
- [ ] **Step 3: Implement** (amounts through `f.money(fromMillimes(…))`; the slip's line sits beside its potential
  return).
- [ ] **Step 4: Run** `npx vitest run`, `npm run typecheck`, `npm run lint` → all pass.
- [ ] **Step 5: Leave uncommitted**

---

### Task 7: Gates, browser check, docs

- [ ] Backend: `go vet ./...`, `golangci-lint run` → 0 issues; `go test -p 1 -tags=integration ./...` → pass;
  `internal/casino/wallet` coverage ≥ 90 %.
- [ ] Frontend: `npx vitest run`, `npm run typecheck`, `npm run lint`, `npm run build` → pass.
- [ ] Browser (mocks, `VITE_API_MOCKS=on`): Wallet's month line, a capped bet in My bets, the slip's line, at 390 and
  1366 px, EN and AR.
- [ ] Docs: `HANDOFF.md` status (C done), `docs/MISSING.md` (not an owner setting; the aggregator isn't told a credit
  was cut; the cross-month take-back shortcut; owner reports don't flag capped players), a `docs/architecture.md`
  pointer.
- [ ] Leave uncommitted.
