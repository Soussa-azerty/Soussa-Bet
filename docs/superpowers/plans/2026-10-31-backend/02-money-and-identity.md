# M3 Money core · M4 Identity

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** The account tree and a double-entry ledger that can't overdraw, double-apply or lose a movement (M3); sign-in with one device / one IP, staff TOTP, password resets, SMS, rate limits and audit, wired to the existing login screens (M4).
**Global Constraints / Review Focus:** [00-index.md](00-index.md). **Spec:** §4, §5.2–5.5, §5.15–5.17, §8, §9, §10.3–10.4.

---

## M3 — Money core

### Task 3.1: Accounts and ledger schema

**Files:** Create `backend/migrations/0002_accounts_ledger.up.sql`/`.down.sql`, `backend/internal/ledger/schema_test.go`.

- [ ] **Step 1: Write the migration** for `accounts`, `account_profiles`, `contacts`, `wallets`, `ledger_txns`, `ledger_entries` (monthly partitions + a job-created next partition), `ledger_txn_scopes`, `idempotency_keys`, `reconciliation_runs`, and one `SEQUENCE` per reference prefix (`ref_tx`, `ref_tp`, `ref_dp`, `ref_wd`, `ref_cc`, `ref_cb`, `ref_rq`, `ref_pw`, `ref_si`, `ref_bt`) — columns per spec §9. `wallets` has `CHECK (floor IS NULL OR balance >= floor)`; `debt` wallets use `CHECK (balance <= 0)`. Grants: `app` gets `SELECT, INSERT` only on `ledger_txns`, `ledger_entries`, `ledger_txn_scopes`.
- [ ] **Step 2: Write failing tests** (integration): `TestWalletFloorEnforced` (UPDATE a cash wallet to −1 → check violation); `TestDebtWalletCantBePositive`; `TestLedgerAppendOnly` (as `app`: `UPDATE ledger_entries …` and `DELETE …` → permission denied).
- [ ] **Step 3: Run** `make test-int` → FAIL; apply migration → PASS.
- [ ] **Step 4: Human schema review gate** (`schema-reviewed` label).
- [ ] **Step 5: Commit** `feat(db): accounts and ledger schema`.

### Task 3.2: Account tree service

**Files:** Create `backend/internal/accounts/{service.go,store.sql,tree.go}` + tests.
**Interfaces — Produces:** `type Role string` (`owner|super_admin|admin|player`); `accounts.Create(ctx, tx pgx.Tx, in CreateInput) (Account, error)` with `CreateInput{ParentID int64; Role Role; DisplayName string; CreatedBy int64}`; `Account{ID int64; PublicID string; Role Role; ParentID *int64; Ancestors []int64; DisplayName string; Status string}`; `accounts.Get(ctx, q, id)`, `accounts.InSubtree(ctx, q, actorID, targetID) (bool, error)`; errors `ErrWrongParentRole`, `ErrParentInactive`. Public IDs: super admins `SA-NN`, admins 4-digit shop code `0142`, players `P-NNNNNN`. Creating an account also creates its wallets (owner `reserve`; SA/admin `balance`; player `cash`, `bonus`, `hold`, `debt`).

- [ ] **Step 1: Write failing tests:** `TestRoleHierarchy` (owner→super_admin ✓, super_admin→admin ✓, admin→player ✓; owner→admin, admin→admin, player→anything → `ErrWrongParentRole`); `TestAncestorsSet` (player's ancestors = [owner, SA, admin]); `TestInSubtree` (SA-01 sees its admin's player; SA-02 doesn't); `TestWalletsCreatedPerRole`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement** (sqlc queries). **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(accounts): account tree with role hierarchy`.

### Task 3.3: Ledger posting

**Files:** Create `backend/internal/ledger/{post.go,post.sql,refs.go,kinds.go}` + `post_test.go`, `post_property_test.go`.
**Interfaces — Produces:**
```go
type Leg struct { WalletID int64; Amount money.Millimes }      // + credit, − debit
type Posting struct { Kind Kind; Prefix string; InitiatorID int64; Meta map[string]any; Legs []Leg }
type Txn struct { ID int64; Ref string; CreatedAt time.Time }
func Post(ctx context.Context, tx pgx.Tx, p Posting) (Txn, error)
var ErrUnbalanced, ErrEmptyLeg, ErrWalletNotFound error
type InsufficientFundsError struct { WalletID int64; Kind string }
```
Algorithm (the tests below pin it; this block fixes the lock order and scope rule):
```
require len(Legs) >= 2, every Amount != 0, Σ Amount == 0
SELECT id, account_id, kind, balance, floor FROM wallets WHERE id = ANY($ids) ORDER BY id FOR UPDATE
for each leg: new = balance + Amount; if floor != NULL && new < floor → InsufficientFundsError
ref = Prefix + nextval(sequence for Prefix)
INSERT ledger_txns; INSERT ledger_entries (balance_after = new); UPDATE wallets SET balance = new
scopes = distinct(touched account ids ∪ all their ancestors); INSERT ledger_txn_scopes (one row each)
```

- [ ] **Step 1: Write failing tests:** `TestPostRejectsUnbalanced`; `TestPostRejectsSingleLeg`; `TestPostInsufficientFunds` (cash 5.000, debit 5.001 → `InsufficientFundsError{Kind:"cash"}`, nothing written); `TestPostWritesBalanceAfter`; `TestRefFormat` (`TP-` + digits, strictly increasing); `TestPostScopesAllAncestors` (a top-up to a player of 0142 is listed for the player, 0142, SA-01 and the owner, not for SA-02); **`TestConcurrentDebitsNeverOverdraw`** (Review Focus #1): wallet 100.000, 50 goroutines each debit 10.000 in their own transaction → exactly 10 succeed, 40 get `InsufficientFundsError`, final balance 0, entries sum matches; property test `TestRandomPostingsKeepInvariants` (`rapid`: random valid postings → Σ all balances == 0, each wallet balance == Σ its entries, no floor broken).
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** `go test -race -tags=integration ./internal/ledger` → PASS, coverage ≥ 90 %.
- [ ] **Step 5: Commit** `feat(ledger): double-entry posting with scopes and row locks`.

### Task 3.4: Player credits and the debt rule

**Files:** Create `backend/internal/ledger/player.go` + test.
**Interfaces — Produces:** `ledger.PlayerWallets{Cash, Bonus, Hold, Debt int64}`; `ledger.CreditPlayerLegs(ctx, tx, pw PlayerWallets, amount money.Millimes) ([]Leg, error)` — returns the player-side legs of a credit; `ledger.DebitWithDebtLegs(ctx, tx, pw, amount) ([]Leg, error)` — used only by resettlement and chargebacks.
```
CreditPlayerLegs:  debt = balance(Debt) (≤ 0); repay = min(amount, −debt)
                   legs: Debt +repay (if > 0), Cash +(amount − repay) (if > 0)
DebitWithDebtLegs: cash = balance(Cash); fromCash = min(amount, cash)
                   legs: Cash −fromCash (if > 0), Debt −(amount − fromCash) (if > 0)
```

- [ ] **Step 1: Failing tests:** **`TestCreditRepaysDebtFirst`** (Review Focus #5: debt −30.000, credit 50.000 → debt 0, cash +20.000); `TestCreditWithoutDebt`; `TestDebitWithDebtNeverNegativeCash` (cash 10.000, debit 25.000 → cash 0, debt −15.000).
- [ ] **Step 2–4:** Run → FAIL → implement → PASS.
- [ ] **Step 5: Commit** `feat(ledger): debt-first player credits`.

### Task 3.5: Idempotency

**Files:** Create `backend/internal/idem/{idem.go,idem.sql,middleware.go}` + tests.
**Interfaces — Produces:** `idem.Do(ctx, tx pgx.Tx, actorID int64, key uuid, requestHash [32]byte, fn func() (status int, body []byte, err error)) (status int, body []byte, err error)`; middleware `idem.Require(next)` that reads `Idempotency-Key` (400 `IDEMPOTENCY_KEY_REQUIRED` when missing on routes marked money-moving) and hashes method + path + body.

- [ ] **Step 1: Failing tests:** `TestReplayReturnsStoredResponse` (same key + body twice → fn runs once, identical status/body); `TestDifferentBodySameKey` → 422 `IDEMPOTENCY_MISMATCH`; `TestConcurrentSameKey` (two parallel calls → one runs, the other `409 IN_PROGRESS` or the replay); `TestFailedOperationNotStored` (fn returns a 5xx error → the key can be retried); `TestKeyScopedPerActor`.
- [ ] **Step 2–4:** FAIL → implement (row `INSERT … ON CONFLICT DO NOTHING` + `SELECT … FOR UPDATE`, in the same transaction as the money change) → PASS.
- [ ] **Step 5: Commit** `feat(idem): idempotency keys for money endpoints`.

### Task 3.6: Reconciliation

**Files:** Create `backend/internal/ledger/reconcile.go` + test; `backend/internal/jobs/{scheduler.go,leader.go}` + tests.
**Interfaces — Produces:** `ledger.Reconcile(ctx, pool, day tunis.Day) (Report, error)`; `Report{WalletMismatches, TxnImbalances []…; Clean bool}`; `jobs.Leader(ctx, pool, lockKey int64, run func(ctx) error)` (advisory lock; second instance waits); `jobs.Daily(at time.Time /* Tunis wall clock */, fn)`.

- [ ] **Step 1: Failing tests:** `TestReconcileCleanAfterPostings`; `TestReconcileDetectsTamper` (as superuser change one wallet balance → `WalletMismatches` has it); `TestDailyOpeningPlusMovesEqualsClosing`; `TestLeaderRunsOnce` (two schedulers, one lock → `run` called once; kill the first → the second takes over).
- [ ] **Step 2–4:** FAIL → implement → PASS. Mismatch increments metric `ledger_reconcile_mismatches_total` (paging alert from 2.6).
- [ ] **Step 5: Commit** `feat(ledger): daily reconciliation and leader-locked jobs`.

### Task 3.7: Demo seed

**Files:** Create `backend/internal/seed/seed.go` + test; `soussabet seed --demo`.

- [ ] **Step 1: Failing test** `TestSeedThenReconcileClean`: seed creates owner, SA-01 Tunis North, admin 0142 · Ariana Soghra, players from `Screens.md` / `frontend/src/routes/admin/data.ts` (Yassine Mansouri, Ines Gharbi, …) with the designs' balances, **through `ledger.Post`** (mint → reserve → SA → admin → players) → `Reconcile` clean; demo logins match `frontend/README.md`.
- [ ] **Step 2–4:** FAIL → implement (refuses to run when `ENV=prod`) → PASS.
- [ ] **Step 5: Commit** `feat(seed): demo network from the designs`.

---

## M4 — Identity

### Task 4.1: Identity, settings, audit and outbox schema

**Files:** Create `backend/migrations/0003_identity.up.sql`/`.down.sql`.

- [ ] **Step 1:** Tables per spec §9: `credentials`, `totp`, `devices`, `sessions` (index on `token_hash`, partial index on active sessions per account), `sign_in_events`, `otp_challenges`, `rate_limit_buckets`, `password_reset_requests`, `settings`, `settings_history`, `audit_log`, `outbox`, `sms_messages`. `app` has no UPDATE/DELETE on `audit_log`, `sign_in_events`.
- [ ] **Step 2: Test** `TestIdentitySchemaGrants` (as `app`, UPDATE `audit_log` → denied). **Step 3: Human schema review gate.** **Step 4: Commit** `feat(db): identity schema`.

### Task 4.2: Crypto: keyring, blind index, passwords, tokens

**Files:** Create `backend/internal/crypto/{keyring.go,blindindex.go,password.go,tokens.go,mobile.go}` + tests.
**Interfaces — Produces:** `crypto.Keyring` with `Seal(plaintext, aad []byte) (ciphertext []byte, keyID string, err error)`, `Open(ciphertext, aad, keyID)`; `crypto.MobileIndex(e164 string) []byte` (HMAC-SHA-256 with the index key); `crypto.NormalizeMobile(s string) (string, error)` → `+216XXXXXXXX`; `crypto.HashPassword(pw string) (string, error)` (Argon2id PHC string; params from config); `crypto.VerifyPassword(pw, phc string) (ok, needsRehash bool, err error)`; `crypto.DummyVerify()` (same cost, for unknown accounts); `crypto.NewToken() (token string, hash [32]byte)` (32 random bytes, base64url); `crypto.CodeHMAC(code string, binding []byte) []byte`.

- [ ] **Step 1: Failing tests:** `TestNormalizeMobile` — `"20 123 456"`, `"+216 20123456"`, `"0021620123456"`, `"21620123456"` → `"+21620123456"`; `"12345678"` (not a Tunisian mobile prefix per the frontend's `mobileSchema`) and `"+33612345678"` → error. `TestSealOpenRoundTrip`; `TestOpenWrongAADFails`; `TestKeyRotation` (seal with k1, rotate to k2, open old data with k1 ID still works, new seals use k2); `TestPasswordVerify` + `TestNeedsRehashWhenParamsChange`; `TestTokenUniqueness` (10 000 tokens, no duplicates).
- [ ] **Step 2–4:** FAIL → implement → PASS. Calibrate Argon2id to ≈ 250 ms on the staging VM and record the parameters in config.
- [ ] **Step 5: Commit** `feat(crypto): keyring, blind index and password hashing`.

### Task 4.3: Settings

**Files:** Create `backend/internal/settings/{settings.go,defaults.go,store.sql}` + tests.
**Interfaces — Produces:** `settings.Get(ctx, q) (Settings, error)` (cached 10 s, invalidated by `NOTIFY settings`); `settings.Update(ctx, tx, actorID, patch) (Settings, error)` (versioned, history + audit); `Settings{SignIn{OneDevice, OneIP bool; SecondDevice string /*refuse|kick*/}; Counters{DailyCashOutLimit money.Millimes; CodeValidHours int}; Cashback{RateBP int; PayoutAt string /*HH:MM Tunis*/; Products []string}; Betting{MaxStake, MaxPayout money.Millimes; LiveDelaySeconds int; CashOutMarginBP int}; Verification{Deadline *time.Time}; SMS{PerMobilePerDay, PerIPPerDay int}; PasswordReset{Mode string /*auto|queue*/}; RTP{FloorBP, CeilingBP int}}`; `settings.Placeholders(s) []string` (keys still at placeholder values).

- [ ] **Step 1: Failing tests:** `TestDefaultsAreBriefDefaults` (one device on, one IP on, second device `refuse`); `TestUpdateWritesHistoryAndAudit`; `TestPlaceholdersListed` (fresh defaults → contains `cashback.rate`, `counters.dailyCashOutLimit`, `counters.codeValidHours`, …); `TestReadyzFailsInProdWithPlaceholders`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(settings): typed owner settings with history`.

### Task 4.4: Rate limiter

**Files:** Create `backend/internal/ratelimit/{limiter.go,limiter.sql}` + tests.
**Interfaces — Produces:** `ratelimit.Allow(ctx, q, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error)` (fixed window, atomic upsert); keys `login:m:<bidx>`, `login:ip:<ip>`, `otp:m:<bidx>`, `otp:ip:<ip>`, `reset:m:<bidx>`, `code:staff:<sessionID>`.

- [ ] **Step 1: Failing tests:** `TestAllowUpToLimit` (5/15 min: 5 ok, 6th refused with retryAfter > 0); `TestWindowRollsOver`; `TestConcurrentCallsCountExactly` (100 parallel → exactly `limit` allowed).
- [ ] **Step 2–4:** FAIL → implement → PASS. A janitor job deletes old buckets. **Step 5: Commit** `feat(ratelimit): database-backed limiter`.

### Task 4.5: SMS sending and the outbox

**Files:** Create `backend/internal/notify/{sender.go,outbox.go,templates.go,fake.go}`, `backend/internal/notify/templates/{en,fr,ar}.txt` + tests. **Blocked by:** O5 for the real adapter only.
**Interfaces — Produces:** `type Sender interface { Send(ctx, to, text, idempotencyKey string) (providerID string, err error) }`; `notify.Enqueue(ctx, tx, msg SMS) error` (`SMS{To string; Template string; Lang string; Data map[string]string}`; refuses non-`+216`); worker `notify.Dispatch(ctx, pool, sender)` with exponential backoff (1 s → 5 min, 8 attempts) then dead letter; `fake.Sender` keeps messages and serves `GET /dev/sms` when `ENV=dev|staging`.
Templates: `otp`, `cashout_code`, `counter_cashout_code`, `new_password`, `device_takeover` in EN/FR/AR; money via `money.Format`.

- [ ] **Step 1: Failing tests:** `TestEnqueueRefusesForeignNumbers`; `TestTemplatesExistInAllLanguages` (every template key in all three files, placeholders match); `TestDispatchRetriesThenDeadLetters`; `TestEnqueueRolledBackSendsNothing` (enqueue inside a rolled-back tx → no SMS); `TestDailyCapPerMobile` (cap reached → `LIMIT_REACHED` `SMS_CAP`).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(notify): transactional SMS outbox`.

### Task 4.6: One-time codes

**Files:** Create `backend/internal/otp/{otp.go,otp.sql}` + tests.
**Interfaces — Produces:** `otp.Create(ctx, tx, purpose Purpose, subjectID int64, binding []byte, ttl time.Duration) (challengeID string, code string, err error)` (6 digits from `crypto/rand`, stored as `CodeHMAC`); `otp.Verify(ctx, tx, challengeID, code string, binding []byte) error` → `ErrInvalid{AttemptsLeft}`, `ErrExpired`, `ErrLocked`, `ErrUsed`; max 3 attempts; resend cooldown 60 s. Purposes: `signup_mobile`, `device_takeover`, `counter_cashout`.

- [ ] **Step 1: Failing tests:** `TestVerifyOK`; `TestWrongCodeCountsDown` (2, 1, then `ErrLocked`); `TestExpired` (ttl 5 min, clock +5 min 1 s); `TestBindingMismatchFails` (same code, different amount binding → invalid); `TestSingleUse`.
- [ ] **Step 2–4:** FAIL → implement (clock injected) → PASS. **Step 5: Commit** `feat(otp): bound one-time codes`.

### Task 4.7: Turnstile and Access verification

**Files:** Create `backend/internal/auth/{turnstile.go,access.go}` + tests.
**Interfaces — Produces:** `auth.VerifyTurnstile(ctx, client *http.Client, secret, token, ip string) error` (POST `https://challenges.cloudflare.com/turnstile/v0/siteverify`; error `ErrTurnstile`); middleware `auth.RequireAccess(verifier)` for the office host using `go-oidc` with keys from `https://<team>.cloudflareaccess.com/cdn-cgi/access/certs`, `ClientID = AUD`, issuer = team domain, header `Cf-Access-Jwt-Assertion`.

- [ ] **Step 1: Failing tests:** `TestTurnstileSuccessAndFailure` (httptest server returning `{"success":true|false}`); `TestTurnstileBypassOnlyInDev`; `TestAccessMissingHeader401`; `TestAccessValidJWT` (test JWKS + signed token → passes); `TestAccessWrongAUD401`.
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(auth): Turnstile and Access JWT checks`.

### Task 4.8: Login, sessions, one device, one IP

**Files:** Create `backend/internal/auth/{login.go,sessions.go,devices.go,middleware.go,handlers.go,store.sql}` + `login_test.go`, `sessions_test.go`; update `backend/api/openapi.yaml`.
**Blocked by:** O17 only for a possible later relaxation to "same network"; build the exact-IP rule now. **Interfaces — Consumes:** 4.2, 4.3, 4.4, 4.6, 4.7. **Produces:** handlers for `GET /api/session`, `POST /api/auth/login`, `POST /api/auth/logout`, `POST /api/auth/device-takeover`; middleware `auth.Session(next)` putting `auth.Actor{AccountID int64; Role Role; SessionID int64}` in the context; `auth.ActorFrom(ctx) (Actor, bool)`; `auth.RequireRole(roles ...Role)`.
Rule (pinned by the tests; spec §5.4):
```
login(mobile, password, remember, turnstile, deviceCookie, ip, ua):
  Turnstile ok? → rate limits (login:m, login:ip) → account by MobileIndex
  unknown or wrong password → DummyVerify/Verify → 401 INVALID_CREDENTIALS (same body, same timing class)
  status paused/closed → 401 INVALID_CREDENTIALS (no account-state disclosure) + SI- event "refused_status"
  device = devices[deviceCookie] or new device (set __Host-sb_dev, 400 days)
  active = active session of account
  if OneDevice && active != nil && active.device != device:
      SecondDevice == refuse → 409 DEVICE_IN_USE {activeDevice, thisDevice}
      SecondDevice == kick   → 409 DEVICE_IN_USE {…, takeoverChallengeId} (OTP to the account's mobile)
  revoke active (same device), create session(device, ip, remember) → set __Host-sb_sess
  staff role → session is "pending TOTP" until 4.9 completes it → 401 TOTP_REQUIRED
  must_change → 403 MUST_CHANGE_PASSWORD (4.10)
every request: session by token hash; revoked/expired → 401 {reason}
  OneIP && session.ip != request ip → revoke(reason ip_changed) → 401 UNAUTHENTICATED {reason: IP_CHANGED}
  device cookie != session.device → 401 {reason: DEVICE_CHANGED}
  non-GET: Origin/Sec-Fetch-Site must be same-site, Content-Type application/json
```
Lifetimes (R5): player `remember` 30 days sliding, otherwise browser-session cookie + 12 h server cap; staff 12 h absolute. Every outcome writes an `SI-` row.

- [ ] **Step 1: Failing tests:** `TestLoginContractMatchesFrontend` (response parses with the frontend's `sessionSchema` example; 409 body with `deviceConflictSchema`); `TestInvalidCredentialsIdentical` (unknown mobile vs wrong password → same status/body); `TestSecondDeviceRefused`; `TestKickRequiresSmsCode` (setting `kick` → 409 with challenge → `device-takeover` with the right code → old session revoked with reason `SIGNED_OUT_ELSEWHERE`, new one active); `TestSameDeviceReLoginReplacesSession`; **`TestIPChangeEndsSessionWithReason`** (Review Focus #4); `TestCSRFOriginRequired` (POST with `Origin: https://evil.example` → 403); `TestPausedAccountRefused`; `TestSignInEventsRecorded`; `TestLoginRateLimited` (6th attempt in 15 min → 429 with `Retry-After`).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(auth): login, sessions and the device/IP rule`.
- [ ] **Seed (moved here from Task 3.7, M3 ledger):** `soussabet seed --demo` also writes the demo logins of `frontend/README.md` (contacts with the encrypted mobile + credentials; owner `50 000 001`, SA-01 `50 000 002`, 0142 `50 000 003`, player Amira `22 123 456`), so they can sign in. M3's seed already creates those accounts, without logins: both tables arrive in M4.

### Task 4.9: Staff TOTP

**Files:** Create `backend/internal/auth/totp.go` + test; office routes `POST /api/office/me/totp/enroll`, `POST /api/office/me/totp/confirm`, `POST /api/auth/totp`.
**Interfaces — Produces:** `auth.VerifyTOTP(ctx, q, accountID, code string) error` (RFC 6238, 30 s step, ±1 step, a used step can't be reused) — also consumed by 5.2 (add funds) and 5.8 (owner password change).

- [ ] **Step 1: Failing tests:** `TestStaffLoginNeedsTOTP` (password ok → 401 `TOTP_REQUIRED`; `POST /api/auth/totp` valid → session active); `TestFirstLoginForcesEnrollment`; `TestTOTPReplayRefused`; `TestPlayerHasNoTOTPStep`.
- [ ] **Step 2–4:** FAIL → implement (secret sealed with the keyring) → PASS. **Step 5: Commit** `feat(auth): TOTP for staff`.

### Task 4.10: Password resets and staff resets

**Files:** Create `backend/internal/auth/reset.go` + test; routes `POST /api/auth/password-reset-requests`, `POST /api/auth/password`, `POST /api/office/accounts/{id}/password`, `GET /api/office/password-reset-requests`. **Blocked by:** O6 (both modes are built; the setting picks one).
**Interfaces — Produces:** `auth.RequestReset(ctx, mobile, ip) (Accepted, error)`; `auth.StaffReset(ctx, actor, targetID, ResetInput{Generate bool; NewPassword string; MustChange bool; SendSMS bool}) error`; `auth.ForcedChange(ctx, actor, newPassword) error`; readable generator `auth.MakePassword()` (`Word-NNNN-Word`, like the frontend's `makePassword`).

- [ ] **Step 1: Failing tests:** `TestResetRequestSameAnswerForUnknownMobile` (202 body parses with the frontend's `passwordResetSchema`; `maskedMobile` = `+216 •• ••• ` + last 3 digits of what was typed, same as the mock); `TestAutoModeSetsAndTextsPassword` (setting `auto`: new password SMS queued, all sessions revoked, `PW-` row); `TestQueueModeListsForOwner`; `TestStaffResetRevokesSessionsAndLogs` (`PW-` ledger-visible event + audit); `TestMustChangeFlow` (login → 403 `MUST_CHANGE_PASSWORD` → `POST /api/auth/password` → session active); `TestPlayerCannotChangeOwnPassword` (`POST /api/auth/password` without `must_change` → 403 `FORBIDDEN`); `TestResetRateLimited` (4th request a day for one mobile → 202 but nothing sent).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(auth): password reset requests and staff resets`.

### Task 4.11: Audit log

**Files:** Create `backend/internal/audit/{audit.go,audit.sql}` + test; route `GET /api/office/audit` (owner).
**Interfaces — Produces:** `audit.Record(ctx, tx, Entry{ActorID int64; Action string; TargetID *int64; Before, After any; IP netip.Addr})`.

- [ ] **Step 1: Failing tests:** `TestRecordInSameTx` (rolled back → no row); `TestAuditListOwnerOnly` (SA → 403); `TestNoSecretsInAudit` (password/code fields are dropped by `Record`).
- [ ] **Step 2–4:** FAIL → implement → PASS. **Step 5: Commit** `feat(audit): staff action log`.

### Task 4.12: Frontend — sign-in for real

**Files:** Modify `frontend/src/features/auth/{api.ts,session.ts,LoginPage…}`, `frontend/src/routes/auth/{LoginPage.tsx,ForgotPasswordPage.tsx}`, `frontend/src/shared/api/client.ts` (`idempotencyKey` option → header), `frontend/src/app/router.tsx` (`RequireRole role="player"` on `/my-bets`, `/wallet*`, `/account/*`; office routes only on the office host), i18n EN/FR/AR; create `frontend/src/features/auth/{Turnstile.tsx,TotpStep.tsx,TakeoverStep.tsx,ChangePasswordStep.tsx}`, `frontend/src/routes/office/TotpEnrolPage.tsx`; tests.

- [ ] **Step 1: Failing tests (vitest + MSW updated to the real contract):** login sends `turnstileToken`; `TOTP_REQUIRED` shows the code step; `DEVICE_IN_USE` with `takeoverChallengeId` shows the SMS step; `MUST_CHANGE_PASSWORD` shows the change step; **`shows the IP-changed message`** (Review Focus #4: a 401 with `reason: IP_CHANGED` lands on login with the EN/FR/AR explanation); player routes redirect to `/login` without a session; a staff session on the player host is sent to `office.[DOMAIN]`; `errorKey` maps every spec §8.2 code to a translated message (no untranslated key in any language).
- [ ] **Step 2: Run** `npm test` → FAIL. **Step 3: Implement.** **Step 4: Run** `npm run typecheck && npm run lint && npm test && npm run build` → PASS.
- [ ] **Step 5: e2e (Playwright, staging):** log in as the demo player; a second browser is refused; logout; staff login with TOTP.
- [ ] **Step 6: Commit** `feat(frontend): real sign-in, TOTP, device takeover and role guards`.
