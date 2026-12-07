# Casino extras — plan index

Spec: `docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md` (approved by the user 2026-11-28).

Six independent pieces, built in this order, one at a time. Each piece's plan is written when the piece starts, so it
builds on the code as the previous piece left it (scope check: one plan per piece). Execution: Native
(superpowers:executing-plans), inline, no subagents (user preference).

| # | Piece | Plan | Status |
|---|---|---|---|
| 1 | Cash-out without SMS code or verification block; send money to anyone below | `01-cashout-and-send.md` | done 2026-11-28 (C1; `946f1f8`, `6124139`, `d9fc6a3`) |
| 2 | Demo play money, 100 TND a day (0015 replaces 0014's table) | `02-demo-play-money.md` | done 2026-11-29 (C2; `d9fc6a3`, `f78840a`, then the demo-balance limit fix; see HANDOFF) |
| 3 | Weekly casino jackpot and its win celebration (0016) | `03-jackpot.md` | done (C3; code 2026-11-29, `744a904`; end checks passed 2026-11-30, HANDOFF "C3–C6") |
| 4 | Most-played carousel and per-player RTP report | `04-carousel-and-rtp-report.md` | done (C4; code 2026-11-29, `744a904`; end checks passed 2026-11-30) |
| 5 | Poster slots with Derja text (user generates the images) | `05-posters.md` | done (C5; code 2026-11-29, `744a904`, `890f721`; end checks passed 2026-11-30); images wait for the user |
| 6 | Ledger and reports: From–To dates for all three roles, owner/admin pages, per-product/per-game (0017), trend charts, previous-period comparison | `06-reports.md` | done (C6; code 2026-11-29, `890f721`, `18ea11e`; `18ea11e` alone fails lint, `0f1f4fb` fixes it; end checks passed 2026-11-30 after one fix to the trend chart, `f363c45`) |

## Before piece 1

- The user commits the current uncommitted work (seed, 0014, apigen, settings, strings) — they said they will. Task
  1.1 edits `openapi.yaml` and regenerates code, so it waits for that commit.
- Docker Desktop running: integration tests start PostgreSQL with testcontainers (`internal/db/dbtest`), and Task 1.6
  needs the dev stack.

## Every piece

- Migrations go to the user for schema review before they're applied (as 0010–0014 did).
- Claude never commits or pushes unless the user asks; each task ends with a checkpoint listing the changed files.
- A piece is done when its full suite passes: `cd backend && go build ./... && golangci-lint run --build-tags=integration ./... && go test -race -tags=integration ./...`, `make cover`, and `cd frontend && npm run lint && npm run typecheck && npm test`. On the user's Windows machine
`-race` can't run (32-bit gcc) and `make` isn't installed: tests run with `CGO_ENABLED=0` and no `-race`, and `make cover`
by hand (HANDOFF "Rules for every session").
