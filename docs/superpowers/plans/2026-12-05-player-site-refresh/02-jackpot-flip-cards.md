# Piece B — Minor/Major flip cards that grow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each weekly jackpot tier grows by a share of real-money casino stakes; the casino flyer shows Minor and Major
as flip cards (live amount on the front, "First L." and when they won, or "not won yet", on the back).

**Architecture:** Growth is computed when asked, from `game_rounds` (indexed on `created_at`): the claim computes it in
the stake's transaction and stores what it paid; the public pool computes it per unwon tier, cached 10 s per instance.
Migration 0018 adds `stake_share_ppm` and `paid` to `jackpot_drops`. Owner's save takes a stake share in basis points.

**Tech Stack:** Go 1.27 + pgx + sqlc (`CGO_ENABLED=0 go generate ./...`), integration tests with testcontainers
(`go test -p 1 -tags=integration`, Docker Desktop running), openapi → `npm run gen:api` (zod + mock examples),
React + Vitest.

**Spec:** `docs/superpowers/specs/2026-12-05-player-site-refresh-design.md` § B

## Global Constraints

- Money in millimes (`money.Millimes`, int64). Shares: the owner sends `stakeShareBP` (0–1000 = 0–10 %); each tier
  stores parts per million: `minorPpm = stakeShareBP × minorPercent`, `majorPpm = stakeShareBP × 100 − minorPpm`.
- Growth of a tier = ⌊(sum of `game_rounds.stake`, status ≠ 'cancelled', `created_at` in [starts_at, end)) × ppm ÷
  1 000 000⌋, where end = the claim moment (inclusive: the winning stake counts), else min(now, ends_at). One Go func
  does the arithmetic: `casino.Grown(amount money.Millimes, stakes int64, ppm int32) money.Millimes`.
- `drop_at` is never read outside the claim, never answered, never logged (unchanged).
- The public API never sends a winner's full name or public ID: only `casino.MaskName(display)`.
- A drop won before 0018 has `paid` NULL: show `coalesce(paid, amount)`.
- Strings EN/FR/AR. Motion under `motion-safe:` only. Don't commit (the user commits). No `npx prettier`. No `-race`
  (32-bit gcc). `make` isn't installed: run the commands it wraps.
- Gates: backend `go vet ./...`, `golangci-lint run ./...` (0 issues), integration tests of the touched packages,
  the coverage gate for `internal/casino/...` (≥ 90 % hand-written); frontend typecheck, lint, vitest, build.

## Migration 0018 (for the user's review before Task 1 runs)

`backend/migrations/0018_jackpot_growth.up.sql`:

```sql
-- 0018 the weekly jackpot grows with stakes (player site refresh, piece B; spec 2026-12-05 § B). Each tier takes a
-- share of every real-money casino stake in its week (parts per million of the stake; 0 for weeks saved before), and
-- keeps the amount it paid at the win (the starting amount plus that share). NULL paid on a row won before 0018.
ALTER TABLE jackpot_drops
    ADD COLUMN stake_share_ppm integer NOT NULL DEFAULT 0 CHECK (stake_share_ppm BETWEEN 0 AND 100000),
    ADD COLUMN paid            bigint CHECK (paid >= 0),  -- millimes
    ADD CONSTRAINT jackpot_drops_paid CHECK (paid IS NULL OR won_at IS NOT NULL);

GRANT UPDATE (paid) ON jackpot_drops TO app;
```

`backend/migrations/0018_jackpot_growth.down.sql`:

```sql
-- Reverses 0018. Prizes already paid stay in the ledger.
REVOKE UPDATE (paid) ON jackpot_drops FROM app;
ALTER TABLE jackpot_drops DROP CONSTRAINT jackpot_drops_paid, DROP COLUMN paid, DROP COLUMN stake_share_ppm;
```

## Review Focus

- A tier left over from last week: its growth stops at its own `ends_at`, not now (Task 2 test).
- Cancelled rounds, rounds before the week, demo play: never grow a tier (Task 2 test; demo has no `game_rounds`).
- Two tiers due on one stake: still one tier per stake, and each pays its own growth (existing
  `TestOneStakeOneJackpotTier` keeps passing; the grown amount checked in Task 2).
- A winner whose display name is one word, has extra spaces, or is Arabic: `MaskName` (Task 3 unit test).
- The pool polled every 15 s by every lobby: one computation per 10 s per instance (Task 3 cache test).

---

### Task 1: Migration 0018 and its schema test

**Files:**
- Create: `backend/migrations/0018_jackpot_growth.up.sql`, `.down.sql` (exactly as above, once approved)
- Modify: `backend/internal/db/jackpot_schema_test.go` — new `TestJackpotGrowthSchema`

- [ ] **Step 1: Failing test** `TestJackpotGrowthSchema`: as app, insert a drop with `stake_share_ppm` 2500 (ok);
  refused: ppm −1, ppm 100001, `paid` on an unwon row, `paid` −1; as app, `UPDATE ... SET paid = 51000` on a won row
  succeeds and `UPDATE ... SET stake_share_ppm = 1` is refused (permission denied).
- [ ] **Step 2:** `go test -tags=integration -run TestJackpotGrowthSchema ./internal/db/` → FAIL (column missing).
- [ ] **Step 3:** Add the two migration files.
- [ ] **Step 4:** Same command → PASS; `TestJackpotSchema` and the migrations' up/down test (if `internal/db` has one, e.g. `TestMigrationsDownUp`) → PASS.

### Task 2: The claim pays the grown amount

**Files:**
- Modify: `backend/internal/casino/jackpot.sql` — new `-- name: JackpotStakes :one` → `SELECT coalesce(sum(stake), 0)::bigint FROM game_rounds WHERE status <> 'cancelled' AND created_at >= @from::timestamptz AND created_at <= @to::timestamptz`
- Create: `backend/internal/casino/grow.go` — `func Grown(amount money.Millimes, stakes int64, ppm int32) money.Millimes` (⌊stakes × ppm ÷ 10⁶⌋ + amount; math/big if `stakes × ppm` could pass int64 — it can't below 9.2×10¹³ TND of stakes, so a comment `shortcut:` is enough)
- Modify: `backend/internal/casino/wallet/jackpot.sql` — `ClaimJackpot` also returns `stake_share_ppm, starts_at, ends_at`; `SetJackpotTxn` → `SetJackpotPaid` sets `ledger_txn_id` and `paid`
- Modify: `backend/internal/casino/wallet/jackpot.go` — amount = `casino.Grown(d.Amount, stakes(starts_at, min(now, ends_at)), d.StakeSharePpm)`; ledger legs, notification and live event use it
- Test: `backend/internal/casino/wallet/jackpot_test.go`; `backend/internal/casino/grow_test.go` (unit, no build tag)

- [ ] **Step 1: Failing tests:**
  - `TestGrown` (unit): `Grown(50_000, 401_000, 2_500) == 51_002`; `Grown(50_000, 0, 2_500) == 50_000`; `Grown(1, 999_999, 1) == 1`.
  - `TestJackpotGrowsWithStakes` (integration): due minor 50 000 with `stake_share_ppm` 2 500; another player's settled round this week of 400 000, a cancelled one of 900 000, one from before the week of 800 000; Yassine stakes 1 000 → cash 10 000 − 1 000 + 51 002; `paid` = 51 002; notification `amountMillimes` 51002.
  - `TestLeftoverJackpotStopsGrowingAtItsWeekEnd`: a minor from a week that ended 2 days ago (ppm 10 000), rounds of 100 000 inside its week and 500 000 after → paid = amount + 1 000.
- [ ] **Step 2:** `CGO_ENABLED=0 go generate ./...` then `go test -run TestGrown ./internal/casino/` and `go test -p 1 -tags=integration -run 'Jackpot' ./internal/casino/wallet/` → the new ones FAIL.
- [ ] **Step 3:** Implement as listed.
- [ ] **Step 4:** Same commands → PASS, all eight existing wallet jackpot tests included.

### Task 3: The public pool, the week's winners, the owner's save

**Files:**
- Modify: `backend/internal/casino/jackpot.sql` — `JackpotPool` becomes `:many` returning each unwon started drop's `tier, amount, stake_share_ppm, starts_at, ends_at`; new `JackpotWins :many`: `tier, coalesce(paid, amount), won_at, a.display_name` for drops won since the running week's start (`won_at >= (SELECT max(starts_at) FROM jackpot_drops WHERE starts_at <= @now)`), newest first; `InsertJackpotDrop` takes `stake_share_ppm`; `JackpotWeeks` also returns `stake_share_ppm, paid`
- Create: `backend/internal/casino/maskname.go` — `func MaskName(display string) string`
- Modify: `backend/internal/casino/jackpot.go` — `jackpotPool` answers `{minorMillimes, majorMillimes, wins: [{tier, name, wonAt, paidMillimes}]}` (latest win per tier, `wins` always an array); a 10 s cache on `Service` (`jackpotCache struct { mu sync.Mutex; at time.Time; body []byte }`, keyed on `s.Now()`); `setJackpot` takes optional `stakeShareBP` (0–1000, else 400 `common.validation.range` on `stakeShareBP`), splits it as in Global Constraints, puts it in the audit's After; `dropView` gains `currentMillimes` (paid if won, grown if started, else amount) and the week gains `stakeShareBP`
- Test: `backend/internal/casino/jackpot_test.go`, `backend/internal/casino/maskname_test.go` (unit)

- [ ] **Step 1: Failing tests:**
  - `TestMaskName`: "Yassine Mansouri" → "Yassine M."; "  Amira   Ben Salah " → "Amira S."; "Amira" → "Amira"; "أميرة بن صالح" → "أميرة ص."; "" → "".
  - `TestJackpotBannerGrows`: a running week, minor 30 000 ppm 2 500 unwon, major won by Yassine (paid 410 000) this week; a round of 400 000 this week → `minorMillimes` 31 000, `majorMillimes` 0, `wins` = `[{tier: major, name: "Yassine M.", paidMillimes: 410000, wonAt}]`; the raw body never contains `Mansouri` nor Yassine's public ID; another round of 400 000 → same answer (cached); `w.Clock.Add(11 * time.Second)` → `minorMillimes` 32 000.
  - `TestOwnerSavesStakeShare`: save total 10 000 000, 25 %, `stakeShareBP` 100 → rows minor ppm 2 500, major 7 500; `stakeShareBP` 1001 and −1 → 400; no `stakeShareBP` → both 0 (old clients keep working).
  - Update `TestJackpotBanner`'s assertions to the new shape (amounts unchanged with ppm 0).
- [ ] **Step 2:** `go generate`, then `go test -run TestMaskName ./internal/casino/` and `go test -p 1 -tags=integration -run 'Jackpot' ./internal/casino/` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same → PASS.

### Task 4: The contract

**Files:**
- Modify: `backend/api/openapi.yaml` — `getJackpotPool` response adds required `wins` (items `{tier, name, wonAt, paidMillimes}`, all required) and its example; `saveJackpotWeek` body adds `stakeShareBP: { type: integer, minimum: 0, maximum: 1000 }` (optional); `JackpotWeek` adds `stakeShareBP`, each drop `currentMillimes`
- Regenerate: `cd frontend && npm run gen:api`

- [ ] **Step 1:** Edit openapi; `go test -tags=integration -run TestCasinoAnswersMatchContract ./internal/casino/...` → PASS (fix examples until it does).
- [ ] **Step 2:** `npm run gen:api`, `npm run typecheck` → PASS (fix the type errors it shows in `useJackpot` users).

### Task 5: The owner's Jackpot page

**Files:**
- Modify: `frontend/src/routes/owner/JackpotPage.tsx` (a "Stake share" percent field, 0–10, two decimals, starts at 1; sent as `stakeShareBP = round(percent × 100)`; each tier's card shows `currentMillimes` with "now" or "paid"), `frontend/src/features/office/queries.ts:151` (`useSaveJackpot` variables gain `stakeShareBP`), `frontend/src/i18n/{en,fr,ar}/owner.ts`
- Test: `frontend/src/routes/owner/JackpotPage.test.tsx`

- [ ] **Step 1: Failing test** `'saves the stake share in basis points'`: type 1.25 in "Stake share" → POST body has `stakeShareBP: 125`; 10.01 → field error, no request.
- [ ] **Step 2:** `npx vitest run src/routes/owner/JackpotPage.test.tsx` → FAIL. **Step 3:** Implement. **Step 4:** → PASS.

### Task 6: The flip cards in the casino flyer

**Files:**
- Create: `frontend/src/features/casino/useCountUp.ts` — `export function useCountUp(target: number, ms = 900): number` (moved out of `JackpotWin.tsx`; reduced motion → target at once); `JackpotWin` uses it
- Create: `frontend/src/features/casino/JackpotCards.tsx` — `export function JackpotCards()`: two `<button aria-pressed>` cards (Minor, Major) from `useJackpot()`; front = tier + `useCountUp(amount)` or "Won · {paid}"; back = `name` + `f.dateTime(wonAt)` or "Not won yet this week — it can drop on any real-money stake."; CSS 3D flip (`[transform-style:preserve-3d]`, `motion-safe:transition-transform`, `rotate-y-180` via arbitrary `[transform:rotateY(180deg)]`), the hidden face `aria-hidden`
- Modify: `frontend/src/features/casino/api.ts:68-69` (`refetchInterval: 15_000`), `frontend/src/routes/player/CasinoPage.tsx:116-138` (big number = minor + major still to win; the "Minor · …" line goes; `<JackpotCards />` under the text, stacked on phones), `frontend/src/i18n/{en,fr,ar}/player.ts` (`casino.jackpotCard.*`)
- Test: `frontend/src/routes/player/casino.test.tsx`, `frontend/src/features/casino/JackpotWin.test.tsx` (still green)

- [ ] **Step 1: Failing test** `'flips a jackpot card to show who won it'`: `/api/casino/jackpot` answers minor 31 000 unwon, major won by "Yassine M." → the Major card's front says "Won"; click → `aria-pressed="true"` and "Yassine M." visible; the Minor card clicked → "Not won yet this week"; the flyer's heading shows 31.000 TND.
- [ ] **Step 2:** `npx vitest run src/routes/player/casino.test.tsx src/features/casino` → FAIL. **Step 3:** Implement. **Step 4:** → PASS.

### Task 7: Gates, browser, docs

- [ ] Backend: `go vet ./...`, `golangci-lint run ./...`, `go test -p 1 -tags=integration ./internal/casino/... ./internal/db/ ./cmd/soussabet/`, the coverage gate for `internal/casino/...` (Makefile `cover` recipe by hand).
- [ ] Frontend: typecheck, lint, `npx vitest run`, build.
- [ ] Browser (Docker stack on :8000 with a seeded week, or mocks): casino flyer at 390 / 1366 px, EN and AR, both cards flipped; owner Jackpot page saves a share.
- [ ] Docs: HANDOFF status line (B done), `docs/architecture.md` jackpot note (growth, `MaskName`), spec 2026-11-28 §3 pointer to 2026-12-05 § B.
