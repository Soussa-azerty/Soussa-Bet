# Piece 4 — Most-played carousel and per-player RTP report — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans, inline, no subagents (user preference).
> Base: C3's working tree (uncommitted on `0d37514`). Ledger `.superpowers/sdd/04-carousel-and-rtp-report/progress.md`.

**Goal:** the casino lobby opens with the games people play most (with each one's biggest win), and the owner sees
each player's real return with min/max flags (spec 2026-11-28 §4).

**Constraints:** settled real-money rounds only (demo play never reaches `game_rounds`; jackpot prizes aren't rounds);
the index on `game_rounds (created_at)` is in 0016 (approved with C3); no migration here. Every new route gets an
authorization-matrix row, openapi examples, `npm run gen:api`; strings EN/FR/AR. Tests at the end (user, 2026-11-29),
TDD per task.

## Decisions (builder)

- `GET /api/games/top` (anyone): up to 10 enabled non-live games by settled rounds in the last 30 days, each a lobby
  game plus `rounds` and `biggestWinMillimes`; empty list when nothing was played.
- The flags' min and max are `rtp.playerMinBP` / `rtp.playerMaxBP` in settings, written only by
  `PUT /api/office/rtp/player-flags` (owner) `{playerMinBP?, playerMaxBP?}` (0 ≤ min < max ≤ 1 000 000 bp); the RTP
  page's main save keeps them as stored, so neither save wipes the other's fields.
- `GET /api/office/rtp/players?days=7|30|90` (owner): per player with settled rounds in the period: public ID, name,
  counter, rounds, staked, won, `rtpBP` (won × 10 000 ÷ staked, floored; none when nothing was staked), `flagged`
  (outside min/max **and** staked ≥ 50 TND). Flagged first, then by staked. shortcut: the first 200 rows.
- `GET /api/office/rtp/players/{id}?days=` (owner): that player's games, same columns, by staked.
- Both report routes live in `internal/casino` (it owns `game_rounds`; `office` can't import it).

## Tasks

### 4.1 Top games — `casino/top.go`, `top.sql`, tests in `top_test.go`; lobby carousel (`CasinoPage`), scroll-snap,
arrows on desktop, `GameCard` plus "Biggest win"; hidden when empty.

### 4.2 Player returns — settings fields, `office` flags route (+ putRTP keeps them), `casino/rtpreport.go` +
`rtpreport.sql`, tests (flags rule, sort, period, roles, contract); RTP page "Players" section with period chips,
min/max fields, flagged marks and a per-game drill-down.
