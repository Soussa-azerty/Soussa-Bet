# Security — [BRAND] (SoussaBet)

What protects players' money and data, what is faked or switched off outside production, and the risks taken on
purpose. Moved out of `HANDOFF.md` on 2026-12-02. The threat model (threats, controls, accepted risks) is
[security/threat-model.md](security/threat-model.md); the edge (WAF, rate limits, Cloudflare Access in front of
`office.[DOMAIN]`) is in `deploy/terraform/cloudflare/`. Open questions with a security side (O1 licence, O16 players
outside Tunisia, O18 domain and staff emails) are in [TODO.md](TODO.md), "Still open with the user".

## Decisions the user made

- **No CIN anywhere and no ID check at the counter** (session 10, 2026-10-30): sign-up, Personal details, Verification (3 steps), forgot password and the back office collect or show no ID number; staff tick no ID box before paying out.
- ~~**Counter cash-outs are confirmed by an SMS code** (session 10): staff text a 6-digit code to the player's mobile and type it in before Pay out; code pay-outs use the player's own cash-out code.~~ **Replaced on 2026-11-28 (C1):** a counter cash-out is one step, with no SMS code and no verification block ("Cash-out without checks" below).
- **Forgot password is mobile only** (session 10): the new password goes by SMS to the account's mobile.
- **Legal side last** (session 10): the licence question (description O1) is left for the end and only blocks go-live (Task 13.7). The user declined a switchable ID-check module ("leave the plan as it is"). Don't integrate providers that work without a licence: Claude explained why it won't plan a real-money launch before a lawyer confirms it's allowed.
- **RTP 2-step approval** (2026-12-02): while the owner has it on, `PUT /api/office/rtp` needs the owner's
  authenticator code (`totpCode`, never saved; one attempt of the 5-per-15-minutes budget, each code once). The settings
  save (`PUT /api/office/settings`) keeps the RTP section as saved, so it can't switch 2-step off or overwrite RTP.
  The player-flags route (`PUT /api/office/rtp/player-flags`) needs no code: it sets report flags only.
- **Second device** (2026-11-26): signing in on a new device while the account is live elsewhere signs the other device out, after an SMS code to the account's mobile (the existing "kick" rule, now the default in `settings/defaults.go`; the owner can still choose "Refuse it" in Settings). A database that saved "refuse" keeps it until the owner switches it.
- **One IP per session: off** (2026-12-07, closes O17): mobile networks change IPs often, so a new IP no longer signs anyone out, staff included (`signIn.oneIp` in `settings/defaults.go`; the owner can turn it on in Settings). A session still needs its own browser's device cookie. A database that saved the sign-in settings before this keeps "on" until the owner switches it.

## Production on Railway + Cloudflare Pro (2026-12-06)

Runbook: [`deploy/railway/README.md`](../deploy/railway/README.md).

- **Origin reachable only through the Tunnel:** the api service has no public Railway domain; cloudflared reaches it
  at `api.railway.internal:8080`. That is what makes trusting `CF-Connecting-IP` (`TRUST_CLOUDFLARE`, required in
  prod) safe. Any other service added to the same Railway environment can reach the api too and could forge that
  header: keep the environment to Postgres, api, worker and cloudflared.
- **Least-privilege database logins:** api and worker connect as `soussabet_api` (group `app`, no DDL). Only the
  worker service has `soussabet_migrate` (`MIGRATE_DATABASE_URL`, for its pre-deploy `migrate up`). Railway can't
  limit a variable to the pre-deploy step, so the running worker's environment holds it too; the worker takes no
  requests, and the api never has it. Railway's `postgres`
  superuser is for `deploy/db/bootstrap.sql` only, and Postgres's TCP proxy stays off outside that step.
- **Rate limits for shared carrier IPs:** the Pro plan counts by IP only, and up to 300 players can share one CGNAT
  IP, so per-IP limits are 300 (edge and API); per-mobile and per-account limits are unchanged and do the real work
  against guessing, with Turnstile in front of sign-in, sign-up and reset.
- **Memory under a sign-in burst:** at most 8 Argon2id hashes run at once (`crypto.idKey`, 512 MiB); the rest wait.
- **No caching of API answers:** every API answer defaults to `Cache-Control: no-store`.
- **First owner:** `soussabet owner <mobile> <name>` works only on a database with no accounts; it prints a random
  password once (must change at first sign-in, then the authenticator is enrolled). It needs the production
  `KEYRING`; the dev keyring is used only with `ENV=dev` set.

## Dev-only bypasses (must stay off in production)

- **SMS codes and staff TOTP in dev:** with `ENV=dev`, `otp.Codes.Dev` passes every SMS code (`000000`) and package
  auth skips staff TOTP entirely (`backend/internal/otp/otp.go`, `backend/internal/auth/totp.go`). Remove both once a
  real SMS provider and enrolled authenticators are in use. Another session added them after S7's full suite; M12's
  review didn't cover them (`HANDOFF.md`, S9's "Carried over").
- **Turnstile in dev:** with `ENV=dev` and no Turnstile secret, the bot check passes; outside dev a missing secret
  fails closed (`backend/internal/auth/turnstile.go`).
- **Fake providers:**
  - The fake gateway and its `/api/dev/pay/{ref}` page run outside production only; staging players can credit their own test deposits with it.
  - The fake aggregator's dev game page (`/api/dev/games/{id}`) runs outside production only; staging players can win money with it.
- `public/mockServiceWorker.js` is copied into `dist/`. It's inert (never registered in production); since session 11, `public/.assetsignore` leaves it out of the Cloudflare deploy.
- Demo passwords in `src/mocks/db.ts` are plain text, mock only; the real API hashes them.

## Risks taken on purpose

- **Cash-out without checks (2026-11-28, user's decision):** a cashier can pay out any of the counter's players
  without the player there (no SMS code, no ID check), and verification never blocks a withdrawal. The audit log
  (`counter.cash_out`), the drawer and the daily cash-out limit are the only controls left.
- **Payments:**
  - Unverified webhook deliveries are each stored (4 KiB max) with no rate limit: put the provider's IP allowlist on the hooks host at the edge (spec §10.5) when O5 picks a provider.
- **When the R2 adapter lands (M7 review):** R2 doesn't enforce the declared size. Uploads never submitted are deleted after a day by the `verif/` lifecycle rule in `deploy/terraform/cloudflare/r2.tf` (S8), and `upload-url` gives each player 10 URLs an hour (`player.UploadsPerHour`, S8's second run). The upload check (`player.CheckUploads`) runs only in the api outside production: the adapter must run it in production (the worker) first, or the 1-day rule deletes proofs still waiting to be checked. Approved proofs (`review/<id>`) have no retention period yet; that's a question for O1's lawyer.

## CI gates

- **CI gates (M7 review; S8):** `gitleaks` is clean. The 13 example values are reviewed lines in `.gitleaksignore`, and `.gitleaks.toml` allowlists the generated `apigen.gen.go`, whose embedded spec changes on every regen. `govulncheck` is clean: Go 1.27.4 (S6) fixed GO-2026-6859 and `klauspost/compress` v1.20.2 (S8) fixed GO-2026-6865. Its only module-level entry, GO-2026-5932 (x/crypto/openpgp), is unreachable and has no tagged fix. gosec is clean. The authorization matrix (`cmd/soussabet/authz_matrix_test.go`) fails whenever an `openapi.yaml` operation has no row: a new route needs one.

## Infra hardening left

- **Backend deferred minors** (M1 and M2 self-reviews) are the "Final: minor (deferred)" lines in the ledger. Among the M2 ones:
  - a registry login is left on a VM if a deploy aborts;
  - the api's 35 s stop grace is tight;
  - nftables lets any container reach the host's sshd;
  - the Ansible database role needs a `DB_ADMIN_URL` without a query string;
  - the image is built twice on `main`.
