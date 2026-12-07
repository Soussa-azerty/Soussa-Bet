# M7 Player account · M8 Cashback · M9 Payments

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Online sign-up with counter choice, the player's account pages, verification with proof of address, safer gambling and history (M7); the daily cashback job with the 24-hour withdrawal rule (M8); online deposits and withdrawals through a payment gateway adapter (M9). All wired to the existing screens.
**Global Constraints / Review Focus:** [00-index.md](00-index.md). **Spec:** §5.8–5.11, §5.14–5.15, §8.3, §9, §10.3.
**Consumes:** M3–M6 interfaces (`ledger`, `idem`, `auth`, `otp`, `notify`, `settings`, `cashout.CheckWithdrawable`, `audit`).

---

## M7 — Player account

### Task 7.1: Player schema

**Files:** Create `backend/migrations/0006_player.up.sql`/`.down.sql`.

- [ ] **Step 1:** `players` (spec §9), `verification_documents`, `safer_settings`, `notifications`, `notification_prefs`, `favourites`. No CIN or ID columns.
- [ ] **Step 2: Test** `TestNoIdentityDocumentColumns` (information_schema has no column named like `%cin%`, `%id_number%`, `%passport%`). **Step 3: Human schema review gate.** **Step 4: Commit** `feat(db): player schema`.

### Task 7.2: Sign-up

**Files:** Create `backend/internal/player/signup.go` + test; routes `GET /api/counters?governorate` (`[{id, name, address, openingHours}]`), `POST /api/signup/mobile-challenges` `{mobile, turnstileToken}` → `{challengeId}`, `POST /api/signup/mobile-challenges/{id}/verify` `{code}` → `{verificationToken}`, `POST /api/signup` `{verificationToken, email?, password, firstName, lastName, dob, governorate, address, counterId, offer: sports|casino|none, marketing, termsAccepted}` → Session (signed in).

- [ ] **Step 1: Failing tests:** `TestCountersByGovernorate` (active counters only); `TestSignupNeedsVerifiedMobile` (token from an expired or other mobile → 400); `TestSignupCreatesPlayerUnderChosenCounter` (ancestors = owner, the counter's SA, the counter); `TestSignupValidation` (18+, names required, password ≥ 8, `termsAccepted` true, counter in the chosen governorate); `TestMobileTakenOnlyAfterOTP` (the "already registered" answer comes only after the mobile is proven); `TestSignupStartsSession` (one-device rule applies); `TestVerificationStepsAfterSignup` (mobile ✓, details ✓, proof of address to do); `TestOTPSendRateLimited`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(player): online sign-up with counter choice`.

### Task 7.3: Profile

**Files:** Create `backend/internal/player/profile.go` + test; routes `GET /api/me`, `PATCH /api/me` `{email?, address?, language?, oddsFormat?, marketing?}`.

- [ ] **Step 1: Failing tests:** `TestMeShowsIdentityAndCounter` (decrypted fields only for the owner of the data); `TestIdentityFieldsLocked` (`firstName`, `lastName`, `dob`, `governorate` in PATCH → 400 unknown field); `TestLanguageDrivesSMSLanguage`; `TestPATCHAudited`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(player): profile`.

### Task 7.4: Verification and proof-of-address review

**Files:** Create `backend/internal/player/verification.go`, `backend/internal/storage/r2.go`, `backend/internal/office/reviews.go` + tests; routes `GET /api/me/verification`, `POST /api/me/verification/proof-of-address/upload-url` `{contentType, sizeBytes}` → `{url, objectKey, expiresAt}`, `POST /api/me/verification/proof-of-address` `{objectKey}`, `GET /api/office/verifications?status`, `POST /api/office/verifications/{id}/approve`, `…/reject` `{reason}`. **Blocked by:** O7 (reviewer role — default owner), O9 (deadline).
**Interfaces — Produces:** `storage.PresignPut(ctx, key, contentType string, size int64, ttl time.Duration) (url string, err error)`; `storage.PresignGet(ctx, key, ttl)`; `player.VerificationState(ctx, q, playerID) (State, error)` with `State{Steps [3]Step; Complete bool; Deadline *time.Time; WithdrawalsBlocked bool}`; `player.Verifier` implements `cashout.Verifier` (Task 6.4) and replaces `cashout.NeverBlocked` in the API wiring.

- [ ] **Step 1: Verify at setup:** R2 EU endpoint and presigned PUT with a content-length condition (record what R2 enforces; if size can't be enforced in the signature, the worker check in Step 2 is the guard).
- [ ] **Step 2: Failing tests:** `TestUploadURLLimits` (types JPG/PNG/PDF only, ≤ 10 MB, key `verif/<playerPublicID>/<uuid>`, 10-minute expiry); `TestSubmitRejectsForeignKey` (another player's key → 404); `TestWorkerChecksMagicBytes` (a `.png` key holding HTML → rejected, moved to `rejected/`); `TestReviewApprovesAndCompletes` (reviewer role only; audit); `TestRejectNotifiesPlayer`; `TestDeadlineBlocksWithdrawals` (deadline passed + incomplete → `VERIFICATION_REQUIRED` from `cashout.CheckWithdrawable`).
- [ ] **Step 3–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(player): verification with proof-of-address review`.

### Task 7.5: Safer gambling

**Files:** Create `backend/internal/safer/{rules.go,handlers.go}` + tests; routes `GET /api/me/safer-gambling`, `PUT /api/me/safer-gambling/loss-limit` `{period: day|week|month, amountMillimes|null}`, `PUT …/reality-check` `{minutes|null}`, `POST …/break` `{length: 24h|7d|30d}`, `POST …/self-exclusion` `{months ≥ 6}`, `GET /api/me/session-summary` (time since sign-in, net result — for the reality check). **Blocked by:** O11 for the reality-check wording only.
**Interfaces — Produces:** `safer.Check(ctx, q, playerID int64, action Action, amount money.Millimes) error` (`Action ∈ Bet|CasinoDebit|Deposit|PromoOptIn`) → `ON_BREAK`, `SELF_EXCLUDED`, `LIMIT_REACHED{LOSS_LIMIT}`; consumed by 9.3, 10.5, 11.5, 12.1.

- [ ] **Step 1: Failing tests:** `TestLowerLimitNow`, `TestRaiseLimitAfter24h` (pending until +24 h); `TestBreakBlocksBetButNotWithdraw`; `TestSelfExclusionMinimum6Months` (5 → 400) and `TestSelfExclusionIrreversible` (shortening → 400); `TestLossLimitCountsNetLosses` (stakes − wins in the current period, Tunis calendar); `TestNoDepositLimitExists` (no endpoint or setting).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(safer): safer-gambling tools enforced on the server`.

### Task 7.6: Wallet and transfer history

**Files:** Create `backend/internal/player/wallet.go` + test; routes `GET /api/wallet` (`{cashMillimes, bonusMillimes, holdMillimes, debtMillimes, withdrawableMillimes, code|null}`), `GET /api/wallet/movements?type=deposits|cash|withdrawals|cashback&from&to&cursor`, `GET /api/wallet/statement.csv`.

- [ ] **Step 1: Failing tests:** `TestWithdrawableExcludesHoldAndDebt`; `TestMovementsTypes` (cash top-up `TP-`, deposit `DP-`, withdrawal `WD-`, code `CC-`, cashback `CB-` incl. "Not paid" rows with 0); `TestMovementsTunisPeriods`; `TestStatementCSV` (same CSV rules as 5.6).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(player): wallet and transfer history`.

### Task 7.7: Security page, notifications, favourites

**Files:** Create `backend/internal/player/{security.go,notifications.go,favourites.go}` + tests; routes `GET /api/me/sessions`, `GET /api/me/notifications`, `PUT /api/me/notification-preferences`, `PUT|DELETE /api/me/favourites/{slug}`.

- [ ] **Step 1: Failing tests:** `TestSessionsShowsThisDeviceAndRecentSignIns` (from `SI-` rows, IPs masked like the designs `41.226.•••.77`); `TestNotificationsPaged`; `TestPreferencesSaved`; `TestFavouriteIdempotent` (PUT twice → one row).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(player): security, notifications and favourites`.

### Task 7.8: Frontend — sign-up and account pages

**Files:** Modify `frontend/src/routes/auth/{SignupAccountPage,SignupDetailsPage,SignupConfirmPage}.tsx`, `signupDraft.ts`, `frontend/src/routes/account/*`, `frontend/src/features/player/*` (replace `wallet.ts` demo state with queries), `frontend/src/features/casino/favourites.ts`; create `frontend/src/routes/auth/SignupMobileCodeStep.tsx`, `frontend/src/features/player/CounterPicker.tsx`, `frontend/src/routes/owner/VerificationsPage.tsx` (reviewer screen); i18n EN/FR/AR; tests.

- [ ] **Step 1: Failing tests:** sign-up step 1 sends the mobile challenge (Turnstile) and shows the code step; step 2 lists counters for the chosen governorate; step 3 creates the account and lands on Verification; proof-of-address upload PUTs to the presigned URL then submits; Personal saves only editable fields; safer-gambling actions call the API and show `until` dates; transfer history filters call the API; account menu badge uses the API's verification state; reviewer page approves/rejects.
- [ ] **Step 2–4:** FAIL → implement → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging):** sign up online under 0142 with the fake SMS inbox → upload proof of address → reviewer approves → verification complete.
- [ ] **Step 6: Commit** `feat(frontend): sign-up and account pages on the real API`.

---

## M8 — Cashback

### Task 8.1: Cashback schema

**Files:** Create `backend/migrations/0007_cashback.up.sql`/`.down.sql`.

- [ ] **Step 1:** `cashback_runs` (business_date unique, status, started_at, finished_at), `cashback_results` (player_id + business_date unique, net_loss, amount, status `paid|skipped_withdrawal`, txn_id).
- [ ] **Step 2: Human schema review gate.** **Step 3: Commit** `feat(db): cashback schema`.

### Task 8.2: Cashback calculator

**Files:** Create `backend/internal/cashback/calc.go` + `calc_test.go`. **Blocked by:** O8 (code cancel), O10 (sports basis) — defaults below until answered.
**Interfaces — Produces:**
```go
type Inputs struct {
    Day        tunis.Day             // Tunis calendar day D (Task 1.6)
    Stakes     money.Millimes         // Σ stake entries in [D 00:00, D+1 00:00) Tunis, enabled products only
    Wins       money.Millimes         // Σ win entries in the same window (rollbacks net out)
    Withdrawals []time.Time           // online WD requests, CC requests, counter cash-outs
    RateBP     int
    PayoutAt   time.Time             // D+1 at [TIME] Tunis
}
type Result struct { NetLoss, Amount money.Millimes; Status string /* paid | skipped_withdrawal | none */ }
func Compute(in Inputs) Result
```
```
netLoss = Stakes − Wins
if netLoss <= 0                                    → none (no row)
if any w in Withdrawals with PayoutAt−24h < w <= PayoutAt → skipped_withdrawal, Amount 0
else Amount = ⌊netLoss × RateBP ÷ 10000⌋ (money.BasisPoints) → paid (no row if Amount == 0)
```

- [ ] **Step 1: Failing tests:** **`TestCashbackUsesTunisDay`** (Review Focus #3: a stake at 2026-10-16 23:30 UTC belongs to Tunis day 2026-10-17); `TestWithdrawalWithin24hSkips` (withdrawal at `PayoutAt − 1 min` → skipped); `TestWithdrawalJustOutside24hPays` (`PayoutAt − 24 h − 1 s` → paid); **`TestCodeRequestCountsAsWithdrawal`**; `TestCancelledCodeStillCounts` (default for O8); `TestNetWinNoRow`; `TestRateRoundsDown` (net loss 12.345 TND, 10 % → 1.234 TND); `TestDisabledProductExcluded`.
- [ ] **Step 2–4:** FAIL → implement → PASS (coverage ≥ 90 %). **Step 5: Commit** `feat(cashback): calculator with the 24-hour withdrawal rule`.

### Task 8.3: Daily cashback job

**Files:** Create `backend/internal/cashback/job.go` + test.

- [ ] **Step 1: Failing tests:** `TestJobPaysOncePerPlayerDay` (run twice → one `CB-` txn per player, second run is a no-op); `TestJobWritesNotPaidRow` (status `skipped_withdrawal`, amount 0, listed in movements as "Not paid · withdrawal within 24h"); `TestJobResumesAfterCrash` (stop after N players, restart → finishes without duplicates); `TestJobCatchesUpMissedDays`; `TestPaymentRepaysDebtFirst` (uses `CreditPlayerLegs`); `TestJobLeaderLocked`.
- [ ] **Step 2–4:** FAIL → implement (`jobs.Daily` at `settings.Cashback.PayoutAt` Africa/Tunis; batches of 500 players per transaction) → PASS. Metrics: players paid, skipped, total amount; alert if the run hasn't finished 30 min after `[TIME]`.
- [ ] **Step 5: Commit** `feat(cashback): idempotent daily job`.

### Task 8.4: Cashback status API and frontend warnings

**Files:** Create route `GET /api/cashback/status` → `{pendingEstimateMillimes, payoutAt, withdrawalCancels: bool}`; modify `frontend/src/routes/player/{WithdrawPage,CashOutCodePage}.tsx`, `frontend/src/routes/account/TransfersPage.tsx`, `frontend/src/routes/admin/CounterCashOutPage.tsx` (cashback warning from the API); tests.

- [ ] **Step 1: Failing tests:** backend `TestStatusEstimate` (today's net loss × rate); frontend: the withdraw warning shows the API estimate and payout time; transfer history shows "Not paid" rows from the API.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(cashback): status API and withdrawal warnings`.

---

## M9 — Payments

### Task 9.1: Gateway interface and fake gateway

**Files:** Create `backend/internal/payments/{gateway.go,fake/fake.go,contract/contract_test.go}`. **Blocked by:** O5 for the real adapter only.
**Interfaces — Produces:**
```go
type Gateway interface {
    CreateDeposit(ctx context.Context, in DepositRequest) (redirectURL, providerRef string, err error)
    CreatePayout(ctx context.Context, in PayoutRequest) (providerRef string, err error) // may return ErrManual
    ParseWebhook(r *http.Request, body []byte) (Event, error)                           // verifies signature
}
type Event struct { ID, ProviderRef string; Kind string /* deposit_succeeded|deposit_failed|payout_succeeded|payout_failed */; Amount money.Millimes; At time.Time }
```
The fake serves a hosted-page stub at `/dev/pay/{ref}` with Succeed/Fail buttons and posts signed webhooks (including duplicates and out-of-order on request).

- [ ] **Step 1:** Write the contract suite `RunGatewayContract(t, newGateway func() Gateway)`: signature failure rejected; duplicate event IDs returned identically; amounts in millimes round-trip.
- [ ] **Step 2: Run** against the fake → PASS. **Step 3:** Provider-selection checklist in `docs/providers/payments.md`: TND with 3 decimals, hosted page, signed webhooks, payout API, sandbox, EU/TN data handling. **Step 4: Commit** `feat(payments): gateway interface and fake provider`.

### Task 9.2: Payments schema

**Files:** Create `backend/migrations/0008_payments.up.sql`/`.down.sql`.

- [ ] **Step 1:** `payments`, `payment_events` (spec §9; unique `(provider, event_id)`, unique `(provider, provider_ref)`).
- [ ] **Step 2: Human schema review gate.** **Step 3: Commit** `feat(db): payments schema`.

### Task 9.3: Deposits

**Files:** Create `backend/internal/payments/{deposits.go,webhooks.go}` + tests; routes `POST /api/deposits` `{method: card|eWallet|mobile|bank|voucher, amountMillimes, bonusCode?}` → `{ref, redirectUrl}`, `GET /api/deposits/{ref}`, `POST /hooks/payments/{provider}`.

- [ ] **Step 1: Failing tests:** `TestDepositNeverCreditedFromRedirect` (only the webhook credits); **`TestDuplicateWebhookCreditsOnce`** (Review Focus #2: same event twice → one `DP-` txn); `TestOutOfOrderFailedAfterSucceededIgnored`; `TestBadSignature401` (stored as unverified, nothing credited); `TestAmountMismatchFlagged` (webhook amount ≠ request → no credit, alert); `TestDepositBlockedOnBreak` (`safer.Check`); `TestNoDepositLimit` (any amount within the provider's min/max); `TestDepositRepaysDebtFirst`; `TestDepositIdempotencyKey`.
- [ ] **Step 2–4:** FAIL → implement (credit: gateway wallet −X → player via `CreditPlayerLegs`) → PASS. **Step 5: Commit** `feat(payments): deposits with verified webhooks`.

### Task 9.4: Online withdrawals

**Files:** Create `backend/internal/payments/withdrawals.go` + test; route `POST /api/withdrawals` `{method: card|mobile|bank, amountMillimes}` → `{ref, status}`. **Blocked by:** O15 (payout API vs owner queue — both supported; `ErrManual` puts it in the owner queue).

- [ ] **Step 1: Failing tests:** `TestWithdrawalHoldsThenSettles` (cash → hold; `payout_succeeded` → hold → gateway); `TestPayoutFailedReleasesHold`; `TestWithdrawalUsesSharedChecks` (debt, verification deadline, safer state irrelevant for withdrawals); `TestWithdrawalCountsForCashback`; `TestManualQueueVisibleToOwner`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(payments): online withdrawals`.

### Task 9.5: Frontend — deposit and withdraw

**Files:** Modify `frontend/src/routes/player/{DepositPage,WithdrawPage}.tsx`, create `frontend/src/routes/player/DepositReturnPage.tsx` (status after the hosted page); router entry `/wallet/deposits/:ref`; i18n EN/FR/AR; tests.

- [ ] **Step 1: Failing tests:** Deposit posts and navigates to `redirectUrl`; the return page polls `GET /api/deposits/{ref}` until final and shows success/failure; withdraw methods post with an `Idempotency-Key` and show `DEBT_OUTSTANDING`, `VERIFICATION_REQUIRED` and `LIMIT_REACHED` messages.
- [ ] **Step 2–4:** FAIL → implement → PASS (`typecheck`, `lint`, `test`, `build`).
- [ ] **Step 5: e2e (staging, fake gateway):** deposit succeeds → balance updates via SSE (after 11.4) or refetch; failed deposit leaves the balance unchanged.
- [ ] **Step 6: Commit** `feat(frontend): online deposits and withdrawals`.
