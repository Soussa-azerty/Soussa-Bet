# Piece 3 — Weekly casino jackpot and its win celebration — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans, inline, no subagents (user preference).
> Base commit `0d37514`. Ledger `.superpowers/sdd/03-jackpot/progress.md`.

**Goal:** the owner saves a week's jackpot; each tier drops on a random real-money casino stake within the week and is
paid to the winner's cash, with a celebration on the player site (spec 2026-11-28 §3).

**Global constraints:** the drop moment never leaves the server (no API, log, meta or audit field); demo stakes never
win; one stake wins at most one tier; money in millimes, no float; every new route has an authorization-matrix row,
openapi examples and `npm run gen:api`; strings in EN, FR, AR. The user approved migration 0016 on 2026-11-29 and
asked to work through with tests at the end (TDD per task stays; full suites, lint, cover and browser checks after
the last piece). No commits.

## Decisions (builder)

- Claim in one statement: `UPDATE … WHERE id = (SELECT … drop_at <= now AND won_at IS NULL ORDER BY drop_at
  FOR UPDATE SKIP LOCKED LIMIT 1)`, so a racing stake takes the next due tier or nothing, without waiting.
- Prize: kind `jackpot_win`, prefix GR-, house → player (debt first, then cash, as every credit), meta
  `{product: "jackpot", tier, drop}` with no `game`.
- Notification: topic `money` (the CHECK has no jackpot topic), template `jackpot_won`, data
  `{tier, amountMillimes}`; live event `notification` `{type: "jackpot", tier, amountMillimes}`.
- Owner save is behind an Idempotency-Key and an advisory lock; one "next" week only (409 `NEXT_SAVED`).
- The banner sums unwon tiers whose week has started (due or not looks the same).
- The safer-gambling loss limit and cashback ignore the prize (their queries count `stake`/`win` only).

## Tasks

### 3.1 Migration 0016 and its schema test
- `backend/migrations/0016_jackpot.{up,down}.sql` (approved SQL; index on `game_rounds (created_at)` for C4).
- `internal/db/jackpot_schema_test.go` `TestJackpotSchema`: bad rows refused (tier, amount 0, drop outside the week,
  half-won row, a second row for (starts_at, tier)); app can claim (UPDATE won_*) but not change amount or drop_at.

### 3.2 Winning on a stake (`internal/casino/wallet`)
- `jackpot.go` + `jackpot.sql`: `ClaimJackpot`, `SetJackpotTxn`, `InsertJackpotNotification`; `ledger.KindJackpotWin`.
- Called in `debit` after `AddStake` (never in the demo branch).
- `jackpot_test.go`: due tier paid to cash on a stake (balance in the answer, notification, ledger kind/meta);
  not before its drop; bonus-funded stake pays cash; debt repaid first; one stake one tier; the other tier on the
  next stake; a retried debit pays once; demo never wins; an unwon tier from a past week is paid; concurrent stakes
  of two players claim one tier once.

### 3.3 API (`internal/casino/jackpot.go`, `jackpot.sql`)
- `GET /api/casino/jackpot` (public) → `{minorMillimes, majorMillimes}`.
- `GET /api/office/jackpot` (owner) → `{current?, next?, past[]}`; a week `{startsAt, endsAt, drops: [{tier,
  amountMillimes, wonBy?, game?, wonAt?}]}`.
- `POST /api/office/jackpot` (owner, Idempotency-Key) `{totalMillimes, minorPercent}` → 201 the week. Drop moments
  from `crypto/rand`, uniform in the week. Audit `jackpot.set` without drop moments.
- Tests `jackpot_test.go`: starts now when none runs, next starts at the running end, third refused; amounts split
  (minor floored); validation; roles; no answer contains `drop`; banner sums; openapi contract.

### 3.4 Reports
- `Aggregate`'s wins and ggr include `jackpot_win`; test in `reports_test.go`. Check the staff ledger's view.

### 3.5 Frontend
- Owner `/owner/jackpot` page and nav; lobby banner shows Minor and Major (60 s refresh), nothing when both are 0.
- `JackpotWin` dialog in `PlayerLayout` (stream topic `notifications`, event `notification`): coins burst, tier,
  amount counting up, mascot, "Keep playing", close button; reduced motion: no particles, final amount at once.
- Notification template `jackpot_won`; strings EN/FR/AR; tests for each.
