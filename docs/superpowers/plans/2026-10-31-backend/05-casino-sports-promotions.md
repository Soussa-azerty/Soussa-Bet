# M10 Casino · M11 Sports · M12 Promotions

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Casino, live casino and virtuals through an aggregator with a seamless wallet that applies every provider transaction exactly once (M10); sports and in-play from a data feed with live prices over SSE, bet placement, automatic settlement, resettlement and cash-out (M11); promotions and the bonus wallet (M12). Fake providers first; real adapters must pass the same contract suites.
**Global Constraints / Review Focus:** [00-index.md](00-index.md). **Spec:** §5.10–5.13, §6.3–6.4, §8.3, §9, §10.5, §11.6.
**Consumes:** `ledger.Post`, `ledger.CreditPlayerLegs`, `ledger.DebitWithDebtLegs`, `idem.Require`, `auth.Actor`, `safer.Check`, `settings.Get`, `jobs.Leader`, `reports` aggregates.

---

## M10 — Casino, live casino, virtuals

### Task 10.1: Aggregator interface, fake aggregator, contract suite

**Files:** Create `backend/internal/casino/{aggregator.go,fake/fake.go,contract/contract.go}`, `docs/providers/aggregator.md`. **Blocked by:** O4 for the real adapter only.
**Interfaces — Produces:**
```go
type Aggregator interface {
    Catalog(ctx context.Context) ([]Game, error)
    Launch(ctx context.Context, in LaunchRequest) (url string, err error) // in: player token, game, mode real|demo, language, return URL
    SetRTP(ctx context.Context, gameID, variant string) error            // may return ErrUnsupported
    VerifyCallback(r *http.Request, body []byte) error                   // signature + timestamp skew ≤ 60 s
}
```
The fake runs game rounds against our hooks endpoints and can, on request, send duplicate debits, a rollback before its debit, credits for unknown rounds, slow responses and timeouts.

- [ ] **Step 1:** Contract suite `RunAggregatorContract(t, …)` (catalog shape, launch URL, signature rejection). **Step 2:** Provider checklist in `docs/providers/aggregator.md`: TND with 3-decimal minor units, seamless wallet with idempotent transaction IDs and rollbacks, certified RTP variants and an API to choose them, live dealer and virtuals content (+ virtuals data for our UI, O14), demo mode, IP ranges, sandbox. **Step 3: Run** against the fake → PASS. **Step 4: Commit** `feat(casino): aggregator interface and fake provider`.

### Task 10.2: Casino schema

**Files:** Create `backend/migrations/0009_casino.up.sql`/`.down.sql`.

- [ ] **Step 1:** `games`, `game_launches` (token hash, player, game, expires), `game_rounds`, `casino_wallet_txns` (unique `(provider, provider_txn_id)`, `tombstone` boolean), `rtp_settings` (spec §9).
- [ ] **Step 2: Human schema review gate.** **Step 3: Commit** `feat(db): casino schema`.

### Task 10.3: Catalog sync and lobby

**Files:** Create `backend/internal/casino/{catalog.go,lobby.go}` + tests; routes `GET /api/games?kind=slots|crash|table|jackpot|live|virtual&category&provider&q&featured&cursor`, `GET /api/games/{slug}` (rules, RTP shown, table limits for live).

- [ ] **Step 1: Failing tests:** `TestCatalogSyncUpserts` (new, changed, removed → disabled not deleted); `TestLobbyFilters` (match the casino page's category, provider and search filters; `?category=crash` from Home); `TestLiveTablesHaveLimits` (`minMillimes`, `maxMillimes`).
- [ ] **Step 2–4:** FAIL → implement (worker job every 15 min, leader-locked) → PASS. **Step 5: Commit** `feat(casino): catalog and lobby`.

### Task 10.4: Game launch

**Files:** Create `backend/internal/casino/launch.go` + test; route `POST /api/games/{slug}/launch` `{mode: real|demo}` → `{url}`.

- [ ] **Step 1: Failing tests:** `TestRealLaunchChecksSafer` (on a break → `ON_BREAK`); `TestDemoNeedsNoSession`; `TestLaunchTokenSingleUseShortLived` (5 minutes; bound to player and game); `TestAggregatorDown503`.
- [ ] **Step 2–4:** FAIL → implement → PASS. Add the aggregator's game origin(s) to the CSP `frame-src`/`img-src` (Task 2.3 config). **Step 5: Commit** `feat(casino): game launch`.

### Task 10.5: Seamless wallet callbacks

**Files:** Create `backend/internal/casino/wallet/{wallet.go,handlers.go}` + tests; routes on the hooks host `POST /hooks/casino/{provider}/{authenticate|balance|debit|credit|rollback}` (exact paths and bodies follow the chosen aggregator's protocol; the internal service API below doesn't change).
**Interfaces — Produces:** `wallet.Debit(ctx, provider, txnID, roundID, playerToken string, amount money.Millimes) (balance money.Millimes, err error)`; `wallet.Credit(…)`; `wallet.Rollback(ctx, provider, txnID string)`.
```
Debit:  INSERT casino_wallet_txns(provider, txnID, type=debit) ON CONFLICT → if it exists: return the stored result
        (tombstone row from an earlier rollback → refuse: "transaction cancelled")
        safer.Check(CasinoDebit) → stake legs: cash first, then bonus → ledger.Post (house +X)
Credit: idempotent by txnID; credits cash via CreditPlayerLegs (bonus-funded round rules: O12)
Rollback(txnID): debit exists and not rolled back → reverse it; debit missing → insert tombstone (type=debit, tombstone)
Every response within the provider's timeout; p99 budget 100 ms (one transaction, player wallets locked by id order)
```

- [ ] **Step 1: Failing tests:** **`TestDuplicateDebitAppliedOnce`** (Review Focus #2); **`TestRollbackBeforeDebitRefusesLateDebit`** (Review Focus #2); `TestRollbackTwiceOnce`; `TestCreditIdempotent`; `TestDebitUsesCashThenBonus`; `TestDebitRefusedOnLossLimit`; `TestBadSignature401`; `TestStaleTimestamp401` (skew 61 s); **`TestConcurrentDebitsSamePlayer`** (Review Focus #1: 20 parallel debits of 10.000 on 100.000 → 10 succeed, balance 0); `TestWalletLatencyBudget` (benchmark: p99 < 100 ms on the CI database for single debits).
- [ ] **Step 2–4:** FAIL → implement → PASS (coverage ≥ 90 %). **Step 5: Commit** `feat(casino): seamless wallet with exactly-once callbacks`.

### Task 10.6: RTP control

**Files:** Modify `backend/internal/office/rtp.go`; create `backend/internal/casino/rtp.go` + test.

- [ ] **Step 1: Failing tests:** `TestRTPChoicePushedToAggregator` (owner saves → `SetRTP` called per changed game; success recorded); `TestRTPUnsupportedShownReadOnly` (`ErrUnsupported` → the API returns `editable: false` for that game); `TestRTPOnlyCertifiedVariants` (a value not in `rtp_variants` → `VALIDATION`).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(casino): RTP choices through the aggregator`.

### Task 10.7: Game history and casino reporting

**Files:** Create `backend/internal/casino/history.go` + test; route `GET /api/me/game-rounds?type&from&to&cursor`; feed rounds into `reports.AggregateHour`.

- [ ] **Step 1: Failing tests:** `TestRoundsListTunisPeriods`; `TestRoundTotalsMatchLedger`; `TestCrashRoundShowsMultiplier` (`cashedOutAt` / `crashedAt` when the provider sends them).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(casino): game history`.

### Task 10.8: Frontend — casino, live casino, virtuals, game page

**Files:** Modify `frontend/src/routes/player/{CasinoPage,LiveCasinoPage,VirtualsPage,GamePage,HomePage}.tsx`, `frontend/src/routes/account/GameHistoryPage.tsx`, `frontend/src/features/casino/*`; tests. **Blocked by:** O14 for the virtuals layout.

- [ ] **Step 1: Failing tests:** lobby filters call the API; favourites use the API; the game page requests a launch URL and renders the provider iframe (real/demo switch, full screen); `ON_BREAK` and `PROVIDER_UNAVAILABLE` show messages; virtuals render the chosen option; game history uses the API.
- [ ] **Step 2–4:** FAIL → implement → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging, fake aggregator):** play a demo round; play a real round → balance and game history update; a duplicate debit from the fake changes nothing.
- [ ] **Step 6: Commit** `feat(frontend): casino on the real API`.

---

## M11 — Sports and in-play

### Task 11.1: Feed interface, fake feed, contract suite

**Files:** Create `backend/internal/sports/feed/{feed.go,fake/fake.go,contract/contract.go}`, `docs/providers/odds-feed.md`. **Blocked by:** O3 for the real adapter only.
**Interfaces — Produces:**
```go
type Feed interface { Run(ctx context.Context, out chan<- Message) error } // reconnects; sends a Snapshot after each (re)connect
type Message interface{ isMessage() }
// Fixture, MarketUpdate{EventID, MarketID, Status open|suspended, Prices []Price{OutcomeID, Decimal string}},
// BetStop{EventID}, Result{MarketID, Outcomes map[string]Outcome /*won|lost|void*/, Version int}, Snapshot{…}
```
The fake replays scripted matches (pre-match, kick-off, goals, suspensions, results, **a result correction after settlement**, disconnect + recovery).

- [ ] **Step 1:** Contract suite (snapshot after reconnect; result versions increase; corrections carry a higher version). **Step 2:** Provider checklist: pre-match + live odds, bet stops, official results with corrections, recovery API, sports/markets coverage for the frontend's sports, Arabic/French names, latency, sandbox. **Step 3: Run** against the fake → PASS. **Step 4: Commit** `feat(sports): feed interface and fake feed`.

### Task 11.2: Sports schema

**Files:** Create `backend/migrations/0010_sports.up.sql`/`.down.sql`.

- [ ] **Step 1:** `sports`, `competitions`, `events` (status `not_started|live|finished` — the brief's three live states), `markets`, `outcomes`, `current_prices`, `bets`, `bet_legs`, `settlement_events` (spec §9). Index for open bets by outcome (settlement fan-out).
- [ ] **Step 2: Human schema review gate.** **Step 3: Commit** `feat(db): sports schema`.

### Task 11.3: Feed ingestion worker

**Files:** Create `backend/internal/sports/ingest/{ingest.go,pricebook.go}` + tests.
**Interfaces — Produces:** `ingest.Run(ctx, pool, feed)` (leader-locked); `prices.Bus` interface `{ Publish(ctx, []PriceChange) error; Subscribe(ctx) (<-chan []PriceChange, error) }` with the PostgreSQL `LISTEN/NOTIFY` implementation (payload chunks < 8000 bytes); snapshot upsert of `current_prices` every 1 s.

- [ ] **Step 1: Failing tests:** `TestOddsRoundedDownAtIngest` ("1.459" → 145); `TestPriceVersionMonotonic`; `TestSuspensionPublishedImmediately`; `TestReconnectSnapshotReconciles` (stale markets from before the disconnect are corrected); `TestFeedSilenceSuspendsLiveMarkets` (no messages for 60 s → live markets suspended + alert); `TestNotifyChunking` (500 changes → several payloads, each < 8000 bytes, none lost).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(sports): feed ingestion and price bus`.

### Task 11.4: Catalog API, price cache and SSE

**Files:** Create `backend/internal/sports/catalog.go`, `backend/internal/sports/prices/cache.go`, `backend/internal/realtime/{sse.go,hub.go}` + tests; routes `GET /api/sports`, `GET /api/events?sport&live&competition&letter&featured&cursor`, `GET /api/events/{id}`, `GET /api/stream?topics=wallet,bets,event:<id>…`.
**Interfaces — Produces:** `prices.Cache.Get(outcomeID) (odds money.OddsCenti, version int64, open bool)`; `realtime.Hub.Publish(topic string, event any)`; SSE events `price`, `market`, `wallet`, `bet`, `notification`, comment heartbeat every 20 s.

- [ ] **Step 1: Verify at setup:** Cloudflare's proxy idle timeout on the chosen plan; keep the heartbeat well under it; SSE through the Tunnel with HTTP/2.
- [ ] **Step 2: Failing tests:** `TestCacheLoadsSnapshotThenFollowsBus`; `TestSSEDeliversPriceUpdate` (< 500 ms locally); `TestSSEHeartbeat`; `TestSSETopicsAuthorized` (wallet/bets only for the signed-in player); `TestSSEConnectionCap` (3 per session); `TestEventFiltersMatchSportsPage` (sport chips incl. "All", live, top leagues, A–Z).
- [ ] **Step 3–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(sports): catalog, price cache and live stream`.

### Task 11.5: Bet placement

**Files:** Create `backend/internal/sports/betting/{place.go,validate.go}` + tests; route `POST /api/bets` `{mode: singles|multiple, stakeMillimes, acceptHigherOdds: bool, selections: [{outcomeId, odds, priceVersion}]}` → `201 {bets: [{ref, …}]}`. **Blocked by:** O13 for the limit values (settings placeholders until then).
```
validate: player signed in; safer.Check(Bet, totalStake); 1 ≤ selections ≤ 20; multiple → one per event
for each selection: cache.Get → market open? price version equal? (higher price + acceptHigherOdds → take the new price)
  else → 409 PRICE_CHANGED {prices}; suspended → 409 MARKET_SUSPENDED
return = money.Return(stake, odds…) ≤ MaxPayout; stake ≤ MaxStake
any live selection → sleep LiveDelaySeconds (context-aware), then re-run the price/suspension checks
one transaction: idem → stake legs (cash first, then bonus; house +stake) → INSERT bets + legs (ref BT-) → store response
singles: one bet per selection, the same stake each (the frontend's rule); totals = stake × count
```

- [ ] **Step 1: Failing tests:** `TestPriceChangedRejected`; `TestHigherOddsAcceptedWhenAllowed`; `TestSuspendedDuringLiveDelay` (suspension arrives during the delay → `MARKET_SUSPENDED`, no stake taken); `TestMultipleSameEventRejected`; `TestPayoutCapped` (`LIMIT_REACHED{MAX_PAYOUT}`); `TestSinglesStakePerSelection`; `TestStakeCashThenBonus`; **`TestConcurrentBetsNeverOverdraw`** (Review Focus #1); `TestBetIdempotent`; `TestOnBreakRefused`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(sports): bet placement with price checks and in-play delay`.

### Task 11.6: Settlement and resettlement

**Files:** Create `backend/internal/sports/settlement/{settle.go,rules.go}` + tests.
**Interfaces — Produces:** worker `settlement.Apply(ctx, pool, r feed.Result) error` (leader-locked, idempotent per `(market, version)`); pure `rules.BetOutcome(legs []Leg) (status string /*won|lost|void|open*/, effectiveOdds []money.OddsCenti)`.
```
for each open or settled bet with a leg in the market:
  newStatus, odds = BetOutcome(legs with this result)        // void legs → odds 100
  newReturn = won ? money.Return(stake, odds) : void-all ? stake : 0
  delta = newReturn − paidSoFar(bet)
  delta > 0 → house −delta, player CreditPlayerLegs(+delta)
  delta < 0 → house +|delta|, player DebitWithDebtLegs(|delta|)    // never negative cash; debt if needed
  record settled_version = result.Version; bet status = newStatus
```

- [ ] **Step 1: Failing tests:** `TestSingleWon`, `TestSingleLost`, `TestVoidLegDropsToOne` (multiple 1.45 × 1.72 with the second void → paid at 1.45), `TestAllVoidRefundsStake`; `TestSettleTwiceNoDoubleCredit` (same version twice); **`TestResettlementAfterWithdrawalBooksDebt`** (Review Focus #5: won 49.880 paid, player withdraws everything, correction to lost → cash 0, debt −49.880, a withdrawal now → `DEBT_OUTSTANDING`); `TestCorrectionLostToWonCredits`; `TestOlderVersionIgnored`.
- [ ] **Step 2–4:** FAIL → implement → PASS (coverage ≥ 90 %). Metric: settlement backlog; alert at > 5 min. **Step 5: Commit** `feat(sports): settlement and resettlement`.

### Task 11.7: Cash-out

**Files:** Create `backend/internal/sports/betting/cashout.go` + test; routes `GET /api/bets?status=open|settled&cursor`, `POST /api/bets/{ref}/cash-out` `{expectedMillimes}`; SSE `bet` events carry the current cash-out value.
```
value = ⌊stake × Π placed odds ÷ Π current odds × (10000 − CashOutMarginBP) ÷ 10000⌋   (void legs: 100 on both sides)
offered only when every remaining leg's market is open; expected ≠ value → 409 PRICE_CHANGED {cashOutMillimes}
```

- [ ] **Step 1: Failing tests:** `TestCashOutValueFormula` (stake 20.000, placed 1.45×1.72, current 1.30×1.72, margin 500 bp → exactly 21192 millimes: 20000 × 24940 ÷ 22360 × 9500 ÷ 10000 = 21192.307… floored, computed with `math/big`); `TestCashOutUnavailableWhenSuspended`; `TestCashOutValueChanged409`; `TestCashOutOnce` (idempotent; settles the bet as cashed out; later results don't pay again).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(sports): cash-out`.

### Task 11.8: Frontend — sports, in-play, bet slip, my bets

**Files:** Modify `frontend/src/routes/player/{SportsPage,InPlayPage,MyBetsPage,HomePage}.tsx`, `frontend/src/features/betting/*` (replace `slip.ts` demo state; keep the slip's UI rules), create `frontend/src/shared/api/useStream.ts` (SSE hook with reconnect + `setQueryData`); tests.

- [ ] **Step 1: Failing tests:** odds buttons show live prices from SSE; a price change while in the slip highlights it and the next Place bet sends the new version; `PRICE_CHANGED` and `MARKET_SUSPENDED` show messages; live bets show a "placing…" state during the delay; my bets list open/settled from the API; cash-out uses the streamed value and handles `PRICE_CHANGED`; the stream hook reconnects after a drop.
- [ ] **Step 2–4:** FAIL → implement → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging, fake feed):** place a multiple; the fake settles it → balance and my bets update live; the scripted correction books a debt and blocks a withdrawal.
- [ ] **Step 6: Commit** `feat(frontend): sports and in-play on the real API`.

---

## M12 — Promotions

### Task 12.1: Promotions engine and bonus wallet

**Files:** Create `backend/migrations/0011_promos.up.sql`/`.down.sql`, `backend/internal/promos/{promos.go,bonus.go}` + tests. **Blocked by:** O12 (terms). Build the mechanics; terms stay settings placeholders.
**Interfaces — Produces:** `promos.OptIn(ctx, actor, promoID) error` (`safer.Check(PromoOptIn)`); `promos.ApplyDepositCode(ctx, tx, playerID, code string, deposit money.Millimes) error`; `promos.Grant(ctx, tx, playerID, amount, reason)` (promotions wallet → player bonus); wagering progress counter per grant.

- [ ] **Step 1: Failing tests:** `TestWelcomeOfferChosenAtSignup`; `TestOptInOnce`; `TestDepositCodeGrantsOnce`; `TestBonusSpentAfterCash` (shared with 10.5/11.5 rules); `TestOptInBlockedWhenExcluded`; `TestWageringProgressCounts`. **Step 2: Human schema review gate.**
- [ ] **Step 3–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(promos): promotions and bonus wallet`.

### Task 12.2: Promotions API and frontend

**Files:** Routes `GET /api/promotions?filter`, `POST /api/promotions/{id}/opt-in`; modify `frontend/src/routes/player/PromotionsPage.tsx`, sign-up offer step, deposit bonus code field; tests.

- [ ] **Step 1: Failing tests:** promotions page filters from the API; Opt in / Join call the API and show state; the deposit bonus code is sent and its error shown.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(frontend): promotions on the real API`.
