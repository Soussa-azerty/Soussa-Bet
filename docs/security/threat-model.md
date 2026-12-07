# [BRAND] Threat model

**Date:** 2026-10-31 · **Status:** reviewed by the user on 2026-10-31 (plan Task 2.1) · **Sources:** backend description (`docs/superpowers/specs/2026-10-31-backend-description.md`) §6, §10, §11, §14; plan `docs/superpowers/plans/2026-10-31-backend/`.

Every control names the plan task that builds it ("1.3" = Task 1.3). A control marked **done** exists in the code today; the rest are planned. Risks we live with are in [Accepted risks](#accepted-risks), each with who accepted it; the ones nobody has accepted yet say **Open**.

## System and trust boundaries

```
 Players / staff browsers ──B1──► Cloudflare edge (WAF, rate limits, Turnstile, Access, Workers Static Assets)
                                        │ B2: Cloudflare Tunnel (outbound-only from the origin)
 Providers (games, payments, SMS) ─B4──►│ hooks.[DOMAIN]
                                        ▼
 Staff ──B5── office.[DOMAIN] ──► cloudflared → api / worker (Go, EU private network)
                                        │ B3
                                        ▼
                                 PostgreSQL (managed, private) · R2 (EU): uploads, backups
 GitHub (code, CI) ──B6──► image registry ──► VMs (deploys, SSH through Access)
```

| # | Boundary | Who is on the untrusted side |
| --- | --- | --- |
| B1 | Browser ↔ edge | Anyone on the internet, players, bots |
| B2 | Edge ↔ origin | Anyone who finds the origin; other tenants of the hosting network |
| B3 | Origin ↔ database and R2 | A compromised api or worker process; someone on the private network |
| B4 | Providers → hooks (and our calls out to them) | Anyone who can send HTTP to `hooks.[DOMAIN]`; a compromised or faulty provider |
| B5 | Staff → office | A stolen staff login; a dishonest staff member |
| B6 | Build and deploy | A malicious dependency or GitHub Action; a stolen CI or operator credential |

B6 is not in the plan's list of five; it is added because supply-chain compromise is one of the spec's §10.1 threats and needs a boundary to sit on.

## Assets

| Asset | What it covers | Worst outcome |
| --- | --- | --- |
| **Money** | Ledger balances (owner reserve, super admin and counter floats, player cash and bonus), holds, cash-out codes, counter drawers, bet stakes and payouts, odds and results that decide payouts | Money created, moved or paid out without a real cause |
| **PII** | Mobile, email, date of birth, address, proof-of-address files; names | Data of players leaked or sold |
| **Sessions and credentials** | Session and device cookies, password hashes, staff TOTP secrets, one-time codes, Access identities | Someone acts as a player or staff member |
| **Settings** | Cashback rate and time, limits, code validity, sign-in rules, RTP | Quiet change that moves money (higher cashback, no limits) |
| **Keys and secrets** | Keyring root keys and pepper, provider HMAC secrets, Tunnel token, Cloudflare and OVH API tokens, the `age` private key, database passwords | Any of the above at once |
| **Availability** | The player site, the counters, provider callbacks | Lost bets and income; extortion ("pay or we keep you down") |

## STRIDE by boundary

S spoofing · T tampering · R repudiation · I information disclosure · D denial of service · E elevation of privilege.

### B1 Browser ↔ edge

| | Threat | Control | Task |
| --- | --- | --- | --- |
| S | Credential stuffing or password guessing on log in | Same answer for unknown mobile and wrong password; app limits per mobile (5 / 15 min) and per IP (30 / 15 min); edge rule per IP-with-NAT; Turnstile on log in | 4.4, 4.7, 4.8, 2.2 |
| S | Stolen password used from another phone | One device per account, `DEVICE_IN_USE`, takeover only with an SMS code to the account's mobile | 4.8 |
| S | SMS abuse: sign-up and reset requests to burn SMS credit or flood a victim | SMS only to `+216`; sends per mobile 5 / hour + daily cap, per IP; reset per mobile 3 / day; Turnstile on sign-up and reset; edge rule 2 | 4.4, 4.5, 4.6, 4.7, 2.2 |
| S | Password-reset takeover | New password goes only by SMS to the account's own mobile (D7); optional forced change; all devices signed out | 4.10 |
| T | Forged amounts, odds or prices in requests | Server recomputes everything; prices checked against the cache with `priceVersion`; schema validation from OpenAPI (done) | 1.4, 11.5 |
| T | Double submit (double tap, two tabs) | `Idempotency-Key` on every money request; wallet rows locked in one transaction | 3.3, 3.5 |
| T | Cross-site request forgery | `SameSite=Strict` cookies, non-GET needs `application/json` and a same-site `Origin` / `Sec-Fetch-Site` | 4.8 |
| T, I | Cross-site scripting steals a session or shows a fake page | React escaping; CSP of spec §10.3 (no inline script, `frame-ancestors 'none'`); self-hosted fonts; cookies `HttpOnly` | 2.3 |
| R | A player denies a bet, deposit or withdrawal | Double-entry ledger with references; every sign-in writes an `SI-` row; app can't edit ledger or sign-in rows | 3.1, 3.3, 4.1, 4.8 |
| I | Reading someone else's data by changing an ID (BOLA) | Every query takes the actor's account or subtree; out-of-subtree answers 404; endpoint × role test matrix | 3.2, 5.5, 13.3 |
| I | Session token theft | 256-bit tokens, only the SHA-256 stored, `__Host-` cookies, `Secure`, bound to device and IP, revocation immediate | 4.2, 4.8 |
| I, D | Following another player's wallet or bets on the live stream, or holding many streams open | `/api/stream`'s `wallet`, `bets` and `notifications` topics are always the signed-in player's own; `event:<id>` carries only public prices; 3 streams per session per API instance, 50 topics per stream, closed after 15 min (done) | 11.4 |
| I | Mobiles or codes in logs | Access log has no bodies and masks mobiles (done); no passwords, codes or tokens logged | 1.3, 4.5 |
| D | DDoS, extortion | Cloudflare DDoS protection, WAF managed rules, 5 rate-limit rules, bot protection on the player host; DDoS runbook (Under Attack mode, tighter limits) | 2.2, 13.5 |
| D | Carrier NAT changes the IP and signs players out (a self-inflicted denial) | One IP per device is off by default (O17, 2026-12-07); if the owner turns it on, the `IP_CHANGED` reason is shown | 4.8, 4.12 |
| E | A player reaches staff endpoints | `/api/office/*` exists only on the office host (done); office host behind Access; role checks per route | 1.3, 2.2, 4.8 |

### B2 Edge ↔ origin

| | Threat | Control | Task |
| --- | --- | --- | --- |
| S | Bypassing Cloudflare and sending a fake `CF-Connecting-IP` to defeat IP rules | Origin opens no inbound port (Tunnel, nftables default drop); the api port is reachable only by cloudflared on the same Docker network; `CF-Connecting-IP` trusted only with `TRUST_CLOUDFLARE=true` (done); `X-Forwarded-For` ignored (done) | 1.2, 1.3, 2.2, 2.4, 2.5 |
| S | Forged staff identity on the office host | The API validates `Cf-Access-Jwt-Assertion` (signature, `aud`, `iss`) on every office request, on top of Access at the edge | 4.7 |
| T | Traffic changed between edge and origin | Tunnel connections are TLS from the origin to Cloudflare | 2.2 |
| I | Tunnel token stolen: an attacker runs a connector and receives live traffic | Token only in the `sops` secrets file, decrypted to tmpfs on the VMs; replica count alert; rotate on suspicion | 2.5, 2.6, 13.5 |
| D | Slow or huge requests exhaust the origin | Server timeouts, 16 KiB headers, 1 MB bodies (done); edge rate limits; two api instances | 1.3, 2.2, 2.4 |

### B3 Origin ↔ database and R2

| | Threat | Control | Task |
| --- | --- | --- | --- |
| S | Someone on the private network logs in to the database | Database on the private network only, TLS required, separate `app` and `migrator` logins with strong passwords | 1.5, 2.4 |
| S | A staging login works on production | Staging and production on separate PostgreSQL servers (roles are server-wide) | 2.4 |
| T | SQL injection | SQL in `.sql` files compiled by sqlc, parameters only | 3.1 onward |
| T | A compromised api rewrites money history | The `app` role can't UPDATE or DELETE ledger, audit or sign-in rows, and has no DDL rights (done for DDL); daily reconciliation raises a paging alert on any mismatch | 1.5, 3.1, 3.6, 4.1 |
| T | Two debits of the same wallet at the same instant overdraw it | Row locks in one transaction, serialization retries (done); `TestConcurrentDebitsNeverOverdraw` | 1.5, 3.3 |
| I | A database dump or backup leaks | PII encrypted in the app (AES-256-GCM, keyring), mobile found by blind index; backups encrypted with `age`; R2 buckets private, EU jurisdiction | 4.2, 2.2, 13.1 |
| I | Malicious upload (proof of address) | Presigned PUT limited to type and size (≤ 10 MB, JPG/PNG/PDF); worker checks magic bytes; reviewers get short-lived links | 7.4 |
| D | A slow query or stuck transaction blocks the pool | `statement_timeout` 5 s, `idle_in_transaction_session_timeout` 10 s (done); pool limit; slow-query dashboard | 1.5, 2.6 |
| E | The app process creates tables or roles | `app` has no DDL rights (done, `TestAppRoleCannotCreateTables`) | 1.5 |

### B4 Providers → hooks

| | Threat | Control | Task |
| --- | --- | --- | --- |
| S | Forged callback credits a win or confirms a deposit | Edge allowlist of provider IPs (empty list blocks all); HMAC over the raw body + timestamp, skew > 60 s refused; mTLS where offered | 2.2, 9.3, 10.5 |
| T | Retried, duplicated or out-of-order messages | Idempotency on the provider's transaction or event ID; a rollback before its debit refuses the late debit; `TestDuplicateDebitAppliedOnce`, `TestDuplicateWebhookCreditsOnce` | 9.3, 10.5 |
| T | Feed sends wrong odds or results | Odds rounded down at ingest, range 1.01–1000.00 (done); max stake and payout; resettlement books a debt instead of a negative balance | 1.6, 11.3, 11.5, 11.6 |
| R | Provider and we disagree about a round or payment | Every ledger entry keeps the provider's transaction ID; daily reconciliation per provider | 3.6, 9.3, 10.5 |
| I | Our calls out follow a redirect to an attacker | No redirects followed on provider calls; strict response schema | 9.1, 10.1, 11.1 |
| D | A provider floods the hooks host | Edge rule 5 (6000 / min); outage behaviour of spec §11.6 (markets suspend, launches answer `PROVIDER_UNAVAILABLE`) | 2.2, 10.4, 11.3 |

### B5 Staff → office

| | Threat | Control | Task |
| --- | --- | --- | --- |
| S | Stolen staff password | Three gates: Cloudflare Access identity, app password, TOTP; one device; 12 h absolute session | 2.2, 4.8, 4.9 |
| T | Money minted into the owner reserve | Owner only, a fresh TOTP code per addition, audit row, reconciliation | 5.2, 4.11, 3.6 |
| T | A super admin or counter sends funds to an accomplice | Acts only within its subtree; every movement shows in the ledgers of all levels above; per-level reconciliation | 3.2, 3.6, 5.6 |
| T | Counter fraud: guessing cash-out codes | Codes from `crypto/rand`, stored as HMAC, short life; 5 failures / 10 min per staff session then `CODE_LOCKED`; lockout alert | 4.4, 6.5, 2.6 |
| T | Counter fraud: staff pay out cash without the player | Counter cash-out needs the 6-digit SMS code sent to the player's mobile (D6); daily cash-out limit per player; drawer counted per Tunis day; counter-fraud runbook | 6.3, 6.4, 13.5 |
| R | Staff deny an action | Audit log with actor, IP, device and request ID for every staff write | 4.11 |
| I | Staff export more data than they should | Exports only within the subtree; mobiles masked in lists | 5.5, 5.6 |
| E | An admin uses owner or super-admin functions | Role checks per route; endpoint × role test matrix | 4.8, 13.3 |

### B6 Build and deploy

| | Threat | Control | Task |
| --- | --- | --- | --- |
| T | Malicious or vulnerable dependency | Pinned versions (TOOLS.md), `govulncheck` and dependabot (done), no dependency outside the allowed list without a reason | 1.1, 1.7 |
| T | A tampered image is deployed | Image SBOM and signature; VMs pull by digest of a signed image | 2.5 |
| T | A stolen GitHub credential deploys to production | Production deploy behind manual approval in a protected environment; deploy jobs off until enabled | 2.5 |
| I | Secrets committed to the repo | `sops` + `age` encrypted files only; `gitleaks` on the whole history (done) | 1.7, 2.5 |
| E | SSH into a VM | No public SSH; SSH only through Cloudflare Access; keys only, no passwords | 2.2, 2.4 |

## Abuse cases (spec §10.1 and §14)

| Abuse case | Where | Answered by |
| --- | --- | --- |
| Account takeover through SMS or password-reset abuse | B1 | Reset to own mobile only, send caps, Turnstile, device binding (4.4–4.10). Residual: SIM swap — see accepted risks |
| Account takeover helped by carrier-NAT IP churn (users used to being signed out ignore warnings) | B1 | One IP per device off by default (O17), sign-in history on the Security page (4.8, 4.12, 7.7) |
| Double-spend races | B1, B3 | Idempotency + row locks + concurrency tests (3.3, 3.5, 10.5, 11.5) |
| Forged provider callbacks | B4 | IP allowlist + HMAC + timestamp + idempotency (2.2, 9.3, 10.5) |
| Counter fraud: code guessing | B5 | Attempt limits, lockout, alert (6.5, 2.6) |
| Counter fraud: collusion (staff and player, or staff alone) | B5 | SMS code to the player, per-player daily limit, drawer counts, reports per counter, fraud runbook (6.3–6.6, 13.5). Residual: no ID check — see accepted risks |
| Staff-account compromise to mint money | B5 | Access + password + TOTP, TOTP per reserve addition, audit, reconciliation (2.2, 4.9, 5.2, 3.6) |
| DDoS and extortion | B1 | Cloudflare protection and rules, runbook (2.2, 13.5) |
| PII leaks | B1, B3 | App-level encryption, BOLA matrix, masked logs, private EU storage (4.2, 13.3, 1.3, 2.2) |
| Supply-chain compromise | B6 | Pinning, scans, SBOM, signed images (1.7, 2.5) |
| §14.1 No ID checks: minors and money laundering | B1, B5 | Not answered by a control: a legal question (O1) that blocks go-live (13.7) |
| §14.2 One IP per device on mobile networks | B1 | Off by default since 2026-12-07 (O17) |
| §14.3 Data stored in the EU | B3 | Encryption (4.2); legality O2 Open, blocks production (13.1) |
| §14.4 Provider doesn't fit (TND with 3 decimals, RTP variants) | B4 | Provider selection criteria; contract suites each adapter must pass (9.1, 10.1, 11.1) |
| §14.5 SMS outage or SMS bill run-up | B1, B5 | Send caps; outbox with retries; counter cash-outs pause while SMS is down (4.5, spec §11.6) |
| §14.6 Single launch: everything must be ready at once | All | Staging from M2, fake providers, load tests, drills, pen test (13.2–13.4) |

## Accepted risks

| Risk | Why it stays | Accepted by | Status |
| --- | --- | --- | --- |
| No ID check at sign-up or before payouts; 18+ is self-declared; a counter pays whoever holds the player's phone | D5: the user removed every CIN and ID check | The user, 2026-10-30 (D5) | Accepted for building; go-live waits for O1 (licence holder and counsel) |
| Data hosted in the EU | D4: allowed when encrypted | The user, 2026-10-30 (D4) | Accepted; legality is O2, blocks production |
| Code reviewed by its author only (no independent reviewer while building) | The user's rule: no subagents, not even for reviews | The user, 2026-10-31 | Accepted; the external penetration test (13.3) is the independent check |
| Mobile possession is the proof for password reset and counter cash-out, so a SIM swap or a stolen unlocked phone takes over the account | Follows from D6 and D7 | The user, 2026-10-31 (threat-model review) | Accepted |
| A session keeps working from a new IP, so a stolen pair of session and device cookies works from anywhere | One IP per device signed players out on carrier NAT, so it is off by default | The user, 2026-12-07 (O17) | Accepted; the owner can turn the rule on in Settings |
| Names stored in plaintext (inside the encrypted database) so staff can search them | Spec §10.3 trade-off | The user, 2026-10-31 (threat-model review) | Accepted |
| Root keys live in `sops`/`age` files, not a key-management service | Spec §10.3 shortcut until the team grows | The user, 2026-10-31 (threat-model review) | Accepted |
| Edge rate limits are generous because many players share one carrier IP; per-account limits do the real work | Spec §10.2 | The user, 2026-10-31 (threat-model review) | Accepted; values tuned after load tests (13.2) |
| The owner is fully trusted: can add funds to the reserve (with TOTP) and reset any password | The brief's role design (§03) | The user, 2026-10-31 (threat-model review) | Accepted |
| GitHub Actions pinned by major tag, not commit SHA | M1 review (deferred minor); dependabot updates them | The user, 2026-10-31 (threat-model review) | Accepted |

## Review decisions

The user's review, 2026-10-31 (plan Task 2.1 Step 2):

- Accepted as written: mobile possession as the proof for reset and counter cash-out; plaintext names and root keys in `sops`/`age`; the fully trusted owner; generous edge rate limits; GitHub Actions pinned by major tag.
- One IP per device (O17): left open then; turned off by default by the user on 2026-12-07.
- Staff sign in to Cloudflare Access with an **email one-time PIN** to listed addresses (O18, identity source). `[DOMAIN]` is not chosen yet: Terraform keeps a placeholder. The owner's address is set (2026-12-07) in `staff.auto.tfvars`, committed because the repo is private (the user's choice).
