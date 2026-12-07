# Piece 6 — Ledger and reports: dates, same pages, per product and game, trends, previous period — Implementation Plan

> Executed inline (superpowers:executing-plans, no subagents), 2026-11-29. Ledger `.superpowers/sdd/06-reports/progress.md`.

**Goal (spec 2026-11-28 §6):** the owner, super admins and admins pick From–To dates on their ledger and reports; the
same report pages for all three; the gaming report split by product and game, with a trend chart and the change
against the previous period.

**Migration:** 0017 `report_daily_games`, approved by the user on 2026-11-29 (the spec's "0016" moved up: C3 took it).

## Decisions (builder)

- `reports.AggregateHour` also fills `report_daily_games` from `ledger_txns.meta` (product, game) in the same run,
  idempotent. While the table is empty, the run starts from the ledger's first day (the one-off backfill). Rounds:
  distinct `meta.round` (casino), else distinct stake transactions (a sports bet). Products: sports, casino,
  liveCasino, jackpot (the prize; game `''`).
- `GET /api/office/reports/gaming` adds `products` (per product: stakes, wins, ggr, rounds), `games` (per product and
  game, with the title) and `series` (stakes, wins, ggr per Tunis day; per month past 92 days; dense).
- `GET /api/office/reports/games/{game}?from&to` (staff, their subtree): the game's totals, its days and the accounts
  directly below; 404 for a slug no game has.
- The previous period: the page asks the same report for the same number of days just before `from` (no API change);
  none for All time; "—" when the previous value is 0.
- All time stays on the ledger only, whose API reads an absent `from` as no limit; the reports don't offer it (their
  API reads an absent `from` as today).
- The period lives in the page URL: `?period=last14`, or `?from=YYYY-MM-DD&to=YYYY-MM-DD` for Custom.
- Owner: Gaming and Transfers (the super admin's pages; rows are the super admins). Admin: Ledger (`OfficeLedger`).
- The chart: hand-written SVG (no chart library is installed), profit bars and stakes/wins lines, the numbers also as
  a table for screen readers.

## Tasks

- 6.1 0017 + schema test; Aggregate's games pass + backfill; tests.
- 6.2 Gaming report's `products`, `games`, `series`; the game report; openapi, contract, matrix.
- 6.3 Frontend: `useReportPeriod` + Custom dates in `ReportControls` on every ledger and report page; owner and
  admin routes; product tiles, By game table, game detail page, trend chart, change against the previous period.
