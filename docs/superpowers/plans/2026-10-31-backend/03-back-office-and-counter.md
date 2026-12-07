# M5 Back office · M6 Counter

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Money moves up and down the tree with requests, account management, ledgers visible to every level above, reports and owner settings (M5); the shop counter tops up, pays out by SMS code and redeems cash-out codes with drawer accounting and limits (M6). Both wired to the existing screens.
**Global Constraints / Review Focus:** [00-index.md](00-index.md). **Spec:** §4, §5.2–5.3, §5.6–5.7, §5.16, §8.3 (office), §9.
**Consumes from M3/M4:** `ledger.Post`, `ledger.CreditPlayerLegs`, `idem.Require`, `accounts.*`, `auth.Actor`/`RequireRole`/`VerifyTOTP`, `otp.*`, `notify.Enqueue`, `ratelimit.Allow`, `audit.Record`, `settings.Get`.

Every office handler: actor from the session; target must be in the actor's subtree (`accounts.InSubtree`) else `404 NOT_FOUND`; money routes go through `idem.Require`; every change writes `audit.Record`.

---

## M5 — Back office

### Task 5.1: Back-office schema

**Files:** Create `backend/migrations/0004_backoffice.up.sql`/`.down.sql`.

- [ ] **Step 1:** `funds_requests` (ref RQ-, from/to account, amount, note, status `open|filled|declined`, timestamps), counter profile columns (shop code, address, governorate, opening hours, manager name) and SA region, `report_daily` (account_id, business_date, deposits, withdrawals, top_ups, cash_outs, stakes, wins, ggr, cashback, players_active).
- [ ] **Step 2: Test** `TestOneOpenRequestPerPair` (unique partial index on open requests from→to). **Step 3: Human schema review gate.** **Step 4: Commit** `feat(db): back-office schema`.

### Task 5.2: Owner adds funds to the reserve

**Files:** Create `backend/internal/office/funds_reserve.go` + test; route `POST /api/office/reserve/additions` `{amountMillimes, totpCode}` → `201 {ref, reserveMillimes}`.

- [ ] **Step 1: Failing tests:** `TestAddFundsRequiresValidTOTP` (wrong code → 403 `FORBIDDEN` with `details.reason: "TOTP_INVALID"`; no ledger txn); `TestAddFundsOwnerOnly` (SA → 403); `TestAddFundsMintsIntoReserve` (mint −X, reserve +X, ref `TX-…`); `TestAddFundsIdempotent`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(office): owner adds funds`.

### Task 5.3: Send, take back, funds requests

**Files:** Create `backend/internal/office/{transfers.go,requests.go}` + tests; routes `GET /api/office/send-context`, `POST /api/office/transfers` `{toId, amountMillimes, note}`, `POST /api/office/transfers/take-back` `{fromId, amountMillimes}`, `POST /api/office/funds-requests` `{amountMillimes, note}`, `POST /api/office/funds-requests/{ref}/fill`, `…/decline`.
**Interfaces — Produces:** `office.Send(ctx, actor, toID, amount, note) (ledger.Txn, error)`; `office.TakeBack(ctx, actor, fromID, amount)`; `office.Request(ctx, actor, amount, note) (ref string, error)`; `office.Fill(ctx, actor, ref)`; `office.Decline(ctx, actor, ref)`.

- [ ] **Step 1: Failing tests:** `TestSendOnlyToDirectChild` (owner → admin directly → 404); `TestSendLimitedToOwnBalance` (`INSUFFICIENT_FUNDS`); `TestTakeBackLimitedToChildBalance`; `TestRequestShowsOnParentSendContext`; `TestFillMovesFundsOnce` (same `Idempotency-Key` twice → identical replay; a new key on a filled request → 409 with `details.reason: "ALREADY_FILLED"`; exactly one txn); `TestDeclineMovesNothing`; `TestTransferVisibleToAllAncestors` (SA→admin send listed in owner's ledger scope).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(office): send, take back and funds requests`.

### Task 5.4: Create super admins, admins and players

**Files:** Create `backend/internal/office/create.go` + test; routes `POST /api/office/super-admins` (owner), `POST /api/office/admins` (SA; `{adminName, address, governorate, managerName, mobile, password, openingFundsMillimes}`), `POST /api/office/players` (admin; `{fullName, dob, mobile, email?, password, firstTopUpMillimes}`).

- [ ] **Step 1: Failing tests:** `TestCreateAdminWithOpeningFunds` (one transaction: account + wallets + SA→admin `TX-`; refused if SA balance too low and then nothing is created); `TestCreatePlayerAt18` (`dob` today −18 years ✓; one day short → `VALIDATION` `dob: underage`); `TestMobileUnique` (existing mobile → `VALIDATION` `mobile: taken`); `TestNoIDFields` (payload with `idNumber` → 400 unknown field — strict decoding); `TestPasswordMin8`; `TestFirstTopUpOptional` (0 → no txn); `TestCreateRoleChecks` (admin creating an admin → 403).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(office): create super admins, admins and players`.

### Task 5.5: Network, accounts, pause, sign-out

**Files:** Create `backend/internal/office/{network.go,accounts.go}` + tests; routes `GET /api/office/network?q`, `GET /api/office/accounts?role&status&q&cursor`, `GET /api/office/accounts/{id}`, `POST /api/office/accounts/{id}/sign-out`, `POST …/pause`, `POST …/resume`.

- [ ] **Step 1: Failing tests:** `TestNetworkSubtreeOnly`; **BOLA** `TestAccountOutsideSubtree404` (SA-01 reads SA-02's admin → 404); `TestSearchByNameIdOrPhone` (phone search uses the blind index on the normalized number; name `ILIKE` on the plaintext name); `TestPauseBlocksSignIn` (paused admin's next request → 401 `UNAUTHENTICATED` and login refused); `TestSignOutRevokesSession` (+ audit); `TestCursorPagination` (stable order, no duplicates across pages).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(office): network and account management`.

### Task 5.6: Ledger views and CSV export

**Files:** Create `backend/internal/office/ledgerview.go` + test; routes `GET /api/office/ledger?events&q&from&to&cursor`, `GET /api/office/ledger.csv` (same filters, streamed).

- [ ] **Step 1: Failing tests:** `TestLedgerShowsSubtreeOnly` (uses `ledger_txn_scopes`); `TestEventFilters` (`TX, TP, DP, WD, CC, CB, RQ, PW, SI` chips); `TestPeriodUsesTunisDays`; `TestCSVMatchesFrontendFormat` (UTF-8 BOM, CRLF, every field quoted, quotes doubled — same as `frontend/src/shared/lib/csv.ts`); `TestCSVStreamsLargeExports` (100 000 rows without loading them all: memory bound in test).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(office): ledger views and export`.

### Task 5.7: Reports and daily aggregates

**Files:** Create `backend/internal/reports/{aggregate.go,queries.sql,handlers.go}` + tests; routes `GET /api/office/overview`, `GET /api/office/reports/transfers`, `GET /api/office/reports/gaming`, `GET /api/office/reports/games/{game}`, `GET /api/office/reports/counter-games`.
**Interfaces — Produces:** worker job `reports.AggregateHour(ctx, pool, hour time.Time)` (idempotent upsert into `report_daily`, leader-locked, catches up gaps); query helpers per report taking `(actor, period)`.

- [ ] **Step 1: Failing tests:** `TestAggregatesEqualRawSums` (random activity → `report_daily` sums == sums over `ledger_entries`/bets/rounds); **`TestReportPeriodTunis`** (Review Focus #3: activity at 23:30 UTC on 16 Oct lands in 17 Oct); `TestReportsScopedToSubtree`; `TestRerunIsIdempotent`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(reports): daily aggregates and back-office reports`.

### Task 5.8: Settings, RTP and owner password

**Files:** Create `backend/internal/office/{settings.go,rtp.go,mypassword.go}` + tests; routes `GET|PUT /api/office/settings`, `GET|PUT /api/office/rtp`, `POST /api/office/me/password` `{current, next, totpCode}`.

- [ ] **Step 1: Failing tests:** `TestSettingsOwnerOnly`; `TestSettingsValidation` (rate 0–10000 bp, payout `HH:MM`, code validity 1–72 h, daily limit > 0, second device ∈ refuse|kick); `TestSettingsChangeAudited`; `TestRTPWithinGuardrails` (override outside floor/ceiling → `VALIDATION`; the frontend RTP page's rules: floor < ceiling, overrides clamp); `TestOwnerPasswordNeedsCurrentAndTOTP`.
- [ ] **Step 2–4:** FAIL → implement (RTP push to the aggregator arrives in 10.6) → PASS. **Step 5: Commit** `feat(office): settings, RTP and owner password`.

### Task 5.9: Frontend — owner and super admin

**Files:** Modify `frontend/src/routes/owner/*`, `frontend/src/routes/super-admin/*`, `frontend/src/features/transfers/SendFunds.tsx`, `frontend/src/features/ledger/*`, `frontend/src/features/reports/*`; create `frontend/src/routes/owner/CreateSuperAdminPage.tsx`, `frontend/src/routes/owner/ResetRequestsPage.tsx` (only if O6 = queue), `frontend/src/features/office/queries.ts`; i18n EN/FR/AR; tests.

- [ ] **Step 1: Failing tests:** each page renders data from the MSW contract handlers (generated examples); Send posts with an `Idempotency-Key` and updates balances from the response; Add funds shows the TOTP error; ledger filters call the API with the right query; CSV export downloads the API file; new Create super admin page validates like Create admin; every new string exists in EN/FR/AR.
- [ ] **Step 2–4:** FAIL → implement with TanStack Query (`useQuery` per page, `useMutation` + invalidation for money actions); remove the demo data these pages used → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging):** owner adds funds (TOTP) → sends to SA-01 → SA-01 sends to 0142 → the movement shows in all three ledgers → reconciliation clean.
- [ ] **Step 6: Commit** `feat(frontend): owner and super-admin screens on the real API`.

---

## M6 — Counter

### Task 6.1: Counter schema

**Files:** Create `backend/migrations/0005_counter.up.sql`/`.down.sql`.

- [ ] **Step 1:** `drawer_days` (counter_id + business_date unique, taken, paid), `cashout_codes` (per spec §9; unique `(counter_id, code_hmac)` among `status = 'waiting'`), `counter_cashout_challenges` (otp challenge id, player, amount, staff session, status).
- [ ] **Step 2: Test** `TestOneWaitingCodePerPlayer` (partial unique index). **Step 3: Human schema review gate.** **Step 4: Commit** `feat(db): counter schema`.

### Task 6.2: Counter dashboard and player search

**Files:** Create `backend/internal/counter/{dashboard.go,players.go}` + tests; routes `GET /api/office/counter` (`{floatMillimes, drawer{takenMillimes, paidMillimes, inDrawerMillimes}, latest[], waitingCodes[]}`), `GET /api/office/counter/players?q`.

- [ ] **Step 1: Failing tests:** `TestDashboardOwnCounterOnly`; `TestPlayerSearchOwnPlayersOnly` (other counter's player → not listed, direct ID → 404); `TestInDrawerEqualsTakenMinusPaid`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(counter): dashboard and player search`.

### Task 6.3: Top-up

**Files:** Create `backend/internal/counter/topup.go` + test; route `POST /api/office/counter/top-ups` `{playerId, amountMillimes}` → `{ref, playerCashMillimes, floatMillimes}`.

- [ ] **Step 1: Failing tests:** `TestTopUpMovesFloatToPlayer` (`TP-`, legs float −X / player via `CreditPlayerLegs`); `TestTopUpRepaysDebtFirst`; `TestTopUpLimitedToFloat`; `TestTopUpOwnPlayersOnly`; **`TestDrawerDayIsTunisDay`** (Review Focus #3: top-up at 23:30 UTC adds to the next Tunis day's `taken`); `TestTopUpIdempotent`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(counter): top-ups`.

### Task 6.4: Counter cash-out confirmed by SMS code

**Files:** Create `backend/internal/counter/cashout.go`, `backend/internal/cashout/limits.go` (shared with 6.5 and 9.4) + tests; routes `POST /api/office/counter/cash-out-challenges` `{playerId, amountMillimes}` → `{challengeId, maskedMobile, expiresAt}`, `POST /api/office/counter/cash-outs` `{challengeId, code}` → `{ref, …}`.
**Interfaces — Produces:** `type cashout.Verifier interface { WithdrawalsBlocked(ctx context.Context, q db.Querier, playerID int64) (bool, error) }` (Task 7.4 provides the real one; until then `cashout.NeverBlocked`); `cashout.CheckWithdrawable(ctx, tx, v Verifier, playerID int64, amount money.Millimes, channel string) error` — returns `INSUFFICIENT_FUNDS`, `DEBT_OUTSTANDING`, `VERIFICATION_REQUIRED` (deadline passed, not verified), `LIMIT_REACHED{DAILY_CASHOUT}` (today's counter cash-outs + code requests + this ≤ limit), used by 6.4, 6.5, 9.4.

- [ ] **Step 1: Failing tests:** `TestChallengeSendsSMSBoundToAmount` (OTP purpose `counter_cashout`, binding = player + amount + counter + staff session; SMS template `counter_cashout_code` in the player's language); `TestCashOutWithRightCode` (player cash −X → float +X, `WD-` channel counter, drawer `paid` +X, counts as a withdrawal for cashback); `TestWrongCodeThreeTimesLocks`; `TestAmountChangeNeedsNewChallenge` (binding mismatch → `CODE_INVALID`); `TestCashOutLimitedByDrawer` (`LIMIT_REACHED{DRAWER}`); `TestDailyLimit`; **`TestWithdrawRefusedWhileDebt`** (Review Focus #5); `TestVerificationDeadlineBlocks` (with a fake `cashout.Verifier` returning blocked); `TestSMSDownMeansUnavailable` (sender failing → challenge creation answers 503 `PROVIDER_UNAVAILABLE`, nothing held).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(counter): cash-out confirmed by SMS code`.

### Task 6.5: Cash-out codes (player request, counter redemption)

**Files:** Create `backend/internal/cashout/{codes.go,expiry.go}` + tests; player routes `POST /api/cash-out-codes` `{amountMillimes}` → `{ref, code, amountMillimes, expiresAt, counter}`, `GET /api/cash-out-codes/current`, `POST /api/cash-out-codes/{ref}/resend`, `DELETE /api/cash-out-codes/{ref}`; counter routes `POST /api/office/counter/codes/check` `{code}`, `POST /api/office/counter/codes/{ref}/pay`.

- [ ] **Step 1: Failing tests:** `TestRequestHoldsAmount` (cash → hold, `CC-`, SMS queued, plain code returned once and never stored); `TestOneActiveCode`; `TestResendCooldown` (60 s); `TestCancelReleasesHold`; `TestExpiryJobReleasesHold` (clock + `[N]` h; leader-locked job); `TestCheckOnlyAtOwnCounter` (another counter checking the code → `CODE_INVALID`, counts as a failure); **`TestCodeBruteForceLocks`** (5 failures in 10 min for one staff session → 423 `CODE_LOCKED` for 15 min + owner alert/audit); `TestPayMovesHoldToFloat` (drawer `paid` +X); `TestPayTwiceOnce` (idempotent; second pay → 409); `TestPayLimitedByDrawer`; `TestCodeRequestUsesSharedLimits` (`cashout.CheckWithdrawable`).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(cashout): cash-out codes`.

### Task 6.6: Admin reports and players list

**Files:** Create `backend/internal/counter/reports.go` + test; routes `GET /api/office/players?filter=all|today|onBreak&q&cursor`, `GET /api/office/reports/transfers` (counter scope), `GET /api/office/reports/counter-games`.

- [ ] **Step 1: Failing tests:** `TestPlayersFilters` (today = played today in Tunis time; on a break = `break_until > now`); no `idCheck` filter exists; `TestCounterReportsScoped`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(counter): players list and counter reports`.

### Task 6.7: Frontend — counter and cash-out code

**Files:** Modify `frontend/src/routes/admin/{CounterTopUpPage,CounterCashOutPage,CounterCodePage,CreatePlayerPage,PlayersPage,TransfersPage,GamesPage}.tsx`, `frontend/src/routes/player/{CashOutCodePage,WithdrawPage}.tsx`; delete `frontend/src/routes/admin/counterStore.ts` and the wallet demo code paths; tests.

- [ ] **Step 1: Failing tests:** Cash out: "Text a code to …" calls the challenge endpoint; the demo-code line is gone (the code only reaches the phone); a wrong code shows `CODE_INVALID` with attempts left; `CODE_LOCKED` shows the lock time; Code page: check → pay; Top up posts with an `Idempotency-Key`; player Cash-out code page shows the current code from the API and cancel/resend work; flows test "pays a counter cash-out only with the code texted to the player" now reads the code from the MSW dev SMS handler.
- [ ] **Step 2–4:** FAIL → implement → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging, fake SMS inbox):** player requests a code → counter 0142 checks and pays → drawer and both ledgers update; counter cash-out by SMS code; wrong code ×3 locks.
- [ ] **Step 6: Commit** `feat(frontend): counter and cash-out codes on the real API`.
