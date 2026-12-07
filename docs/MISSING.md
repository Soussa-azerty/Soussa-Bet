# Missing — [BRAND] (SoussaBet)

Code that isn't built yet, is built smaller than the real thing (`// shortcut:` in the code), or is wrong in a small
way. What waits on a person (a ruling, an account, a provider) is in [TODO.md](TODO.md); security risks are in
[security.md](security.md). The known shortcuts moved out of `HANDOFF.md` on 2026-12-02; the first list is that
day's look through the code.

## Failing tests (2026-12-07)

Not fixed. Both still expect the old limit of 30 an hour per IP, raised to 300 on 2026-12-06; the code is right, the
tests are out of date. They need Docker (`-tags=integration`), so a plain `go test ./...` doesn't show them.

- `TestResetRateLimitedPerIP` (`backend/internal/auth/reset_test.go`): the 31st reset request gets 202, not 429
  (`resetPerIP`).
- `TestOTPSendRateLimited` (`backend/internal/player/signup_test.go`): the 31st sign-up code gets 201, not 429
  (`otpPerIP`).

The "one IP" change ran the whole integration suite of the settings and auth packages only (too little memory on this
PC): the full suite is still to run. For the same reason `frontend/src/app/flows.test.tsx` ("picks two prices into a
double…") can time out (5 s) in a full run; it passes alone.

## Dead-link scan of 2026-12-06

Every link, route, API path, anchor and docs link was checked, and each role's pages were opened in a browser (fake
API): no dead links. What was broken behind working links, now fixed:

- **Turnstile:** `/forgot-password` sent no token, so production would have refused every reset; a second log-in try
  and sign-up's "send the code again" reused a spent token (each works once); and the Railway runbook built the site
  without `VITE_TURNSTILE_SITE_KEY`, which would have refused every log-in and sign-up.
- **Signed-out visitors** could open the wallet, My bets and account pages, which only got 401s: now they log in first.
- **`soussabet reconcile <day>`** runs the 00:30 check on demand; reports' backfill test no longer fails on the 1st–9th.

## Found in the code on 2026-12-02

Fixed the same day: the owner's RTP page shows real figures (realized RTP and wagered over 30 days from
`GET /office/reports/gaming`, casino and live casino; each game's realized RTP; the change log from the RTP section's
saves, `history` in `GET`/`PUT /office/rtp`); the cash-out code page shows the player's own mobile and no longer takes
the hold off twice; the counter's "played today" counts stakes only; `sample.ts` and `SAMPLE_NOW` are gone.

Fixed later that day, on the user's rulings: `deploy/compose/app.yml` runs the worker on each app VM (and
`deploy.sh` deploys and rolls it back with the api; `deploy_test.sh` checks it, 16/16 on 2026-12-02); each leader lock session sets
`idle_session_timeout` (15 s), so the server frees the lock of a leader cut off the network and a standby takes over
(the leader's ping also gives up after 2 s instead of hanging); the RTP page saves 2-step approval (the code is asked
and checked while it's on) and has no "Super admins can adjust" toggle (only the owner adjusts RTP); a guardrail,
cooldown or 2-step change alone can be saved, and the change log shows them.

Not fixed:

- **Beside the worker (06-launch ledger, Task 13.1):** no daily age-encrypted database dump (nor its BackupFailed
  alert), and no read-only database role for on-call reads. Railway's daily backups (kept 7 days) cover part of the first.
- **Production worker, no feed yet:** in production the worker runs the jobs only; the sports feed's ingestion and the
  casino catalog sync wait for the real providers (O3, O4), as before.
- **No RTP cooldown:** a save pushes to the aggregator at once (`office.putRTP`, `Games.Push`). Since 2026-12-07 (the
  user's ruling) the page says so and no longer offers a cooldown; `cooldownMinutes` stays in the API and the saved
  section, unused, for a real one with the provider (O4).
- **No R2 adapter:** `backend/internal/storage` has only the in-memory fake, so verification uploads answer 503 in
  production until the uploads bucket and its keys exist (S9). What the adapter must do is in security.md ("When
  the R2 adapter lands").
- **Daily SMS cap per mobile, at sign-in (found 2026-12-07):** past `sms.perMobilePerDay`, "Forgot password" in mode "auto"
  and the second-device code answer 500 instead of a clear refusal. For "Forgot password" that also tells a stranger the
  mobile has an account (an unknown one gets 202). Unset, the cap does nothing. Sign-up, cash-out codes and the staff
  reset answer 409 `SMS_CAP`.

## Seen in passing (C3–C6 end checks, 2026-11-30)

Fixed on 2026-12-02: the office ledger shows a player's own holds as "Funds held" / "Hold released" (no arrow, no
sign); count strings read "players: 1" (EN/FR, guarded by `i18n/plurals.test.ts`); a job's next run follows its due
time, so an early timer no longer runs it twice; the jackpot banner's line says Minor and Major come back with the next
week once nothing is left to win.

Not reproduced: the super admin's phone dock "clipping 'Transfer report'". At 390 px (375 usable) the English label
fits on one line (text 291–366 px in its 281–375 px cell), French wraps to two clean lines, Arabic fits; at 320 px
English wraps to two lines inside its cell. No change made.

## Known shortcuts

- **Only cashback and the jackpot (2026-12-07, the user's ruling, "for now"):** the six other offers are switched off
  (migration 0021) and gone from the site: their cards, the Sports banner, the sign-up choice (it sends `offer: none`)
  and the bonus code on Deposit. The Promotions page's two cards are fixed: it doesn't read `GET /promotions`. The bonus
  engine stays, tested with the offers on. To bring one back: a migration that enables it, its card and texts (in git
  before `8736c1c`), its terms in the settings, and for a welcome offer its line in `settings.Placeholders`, so
  production waits for the terms. No code ever paid the acca boost.
- **Weekly jackpot (C3, 2026-11-29):** a stake that won a tier keeps the prize when the aggregator later rolls the stake
  back (only the stake comes back); the celebration opens from the live event only (a winner whose stream was down
  gets the notification, not the celebration). The prize is the house's money: no pool is set aside.
- **Jackpot growth (piece B, 2026-12-05):** growth is summed from `game_rounds` when asked, not kept as a running
  total; the banner reuses its answer for 10 s on each instance, so a win shows on the cards up to 10 s late; a stake
  rolled back (its round cancelled) stops counting, so a tier's amount can step down a little; weeks saved before 0018
  grow by nothing, and their winners show the starting amount.
- **Monthly maximum winnings (piece C, 2026-12-06):** 100,000 TND is a constant (`maxwin.Cap`, and the footer's own
  `maxWinnings`), not an owner setting; the casino aggregator hears success for a win the cap cut, so its own reports
  show more paid than we did; a bet raised in one month and taken back in a later one lowers only its last
  `paid_month` (floored at 0); the slip's hint compares the slip's total return, so with several singles it can show
  when each one alone fits; owner reports don't flag capped players; wins paid before 0019 were never counted.
- **Reports (C4, C6):** the per-player RTP report lists the first 200 players (flagged first); while
  `report_daily_games` has no row (before any play), each hourly report run rescans the ledger from its first day; the
  tiles' previous period is a second report request.
- **Demo play money (C2, 2026-11-28):** a demo launch goes to the aggregator in **real mode** (our wallet moves only
  play money), and a real aggregator bills real-mode rounds as real play: play money needs the provider's written OK
  (O4) before launch. `demo_wallets` (a row per player and day played) and `demo_wallet_txns` (a row per demo wallet
  call) are never pruned; prune rows older than a few days once they grow (only retries within the 12-hour session
  read them). Our "Demo · balance" label lies over the game's top-left corner: check that the real provider's layout
  and terms allow it (O4).
- **Payments (M9 review):**
  - A flagged payment (the provider contradicted itself) has no owner route to credit, release or dismiss it; until one exists, an engineer corrects it in the database.
  - (Closed in S5: the wallet header, Withdraw's amount check and the game page read `GET /api/wallet`, reloaded by the stream's wallet events.)
- **Casino (M10, Sessions 21–22):**
  - (Closed in S7: a win on a bonus-funded stake, and a rollback, are split by the stake's cash/bonus share; see Promotions.)
  - A rollback of a debit whose round already has its credit is refused; an aggregator that cancels whole rounds that way needs an engineer to correct the round.
  - Bet placement (S4) locks its markets, then the player's `players` row, before any wallet, as the casino wallet locks the player first; settlement locks its market, then every player it pays in id order. Cash-out (S5) must keep that order.
  - Report turnover counts a rolled-back stake both as a stake and as a win (the GGR is right; the owner's realized RTP reads a little high).
  - Real aggregators: an adapter must give a rollback its own transaction ID (some send the debit's), carry crash multipliers to the credit, and add its game origins to the CSP.
  - Virtual games are gone (`/virtuals` only says "Coming soon" since 2026-12-07); migration 0011 drops `'virtual'` from 0010's `games.kind` CHECK, and catalog sync skips any kind the lobby doesn't offer. Game history leaves out rounds of kinds no longer offered. A dev database whose saved settings still list `virtuals` can't open the owner's Settings page (the generated schema refuses it): reset it.
  - The lobby reads the whole filtered catalogue (every page of `GET /api/games`) and filters its chips on the client; a real catalogue of thousands of games needs a paged grid. Game history lists the period's first 200 rounds (the totals count all).
  - The live casino shows no dealers, player counts or recent rounds until the aggregator sends a live feed (O4; the designs' sample was removed on 2026-12-07); game art is a brand pattern by slug until it sends thumbnails.
  - RTP pushes run after the owner's save commits, one game at a time in the request (up to 5 s each): a target change over a real catalogue of thousands of games wants a background job. A failed push (other than unsupported) isn't shown on the page; the next save asks again (the user chose to leave it for the O4 adapter).
  - In mock mode (`VITE_API_MOCKS=on`) the game iframe loads the dev page URL with no backend behind it, so it shows the app's own page.
  - Demo limit (2026-11-25): a demo URL carries no token, so only our page closes the game at 3 minutes; a copied demo URL plays on at the aggregator (no money moves; ask O4's aggregator for expiring demo sessions). Two tabs on one game can play up to ~10 s past the limit. A chunk the API refuses for any reason (a network error too) stops the demo until the player switches mode. In dev, React's StrictMode runs the clock's effect twice, so a demo opens at 2:50 (production is unaffected).
- **Sports (M11, S4):**
  - Unset betting settings (O13): no max stake or payout, and the in-play delay is the spec's Recommended 5 s.
  - Settlement runs inside the ingestion loop, one transaction per market: while a big market settles, no price, suspension or keepalive goes out. Move it to its own worker if a market's fan-out gets slow.
  - The in-play delay applies when a selection was live at the first check. An event that goes live between that check and the transaction is placed without the delay (its price and suspension are still checked). Since S6 a pre-match event at or past its start time takes no bets, which closes most of this.
  - A pre-match event at or past its start time takes no bets and offers no cash-out until the feed says live or moves its start (S6's I2): a kick-off delayed without the feed moving `start_time` loses pre-match bets meanwhile.
  - After an API restart, every market is closed until the first message on the price bus (S6's I1): at most the worker's 15 s keepalive, about 1 s while prices move.
  - Settlement keeps an outcome's old result when a newer version leaves it out, so a correction naming only the changed outcome would leave two winners; feeds send every outcome. The O3 adapter's contract suite should require it.
  - (Closed in S7: wins and every give-back of a bonus-funded stake, voids, resettlements and cash-outs included, are split by the stake's cash/bonus share; see Promotions.)
  - Wallet and bet events go through PostgreSQL NOTIFY (S5): every posting that moves a player's wallet NOTIFYs inside its transaction, so such commits queue on the notify lock; move them to NATS (§6.4) if the load test shows it. An event sent while an instance's relay reconnects is lost (pages reload when the stream reconnects).
- **Promotions (M12, S7):**
  - No offer runs since 2026-12-07 (0021, above), so missing bonus terms (O12) no longer hold up production's `/readyz`. With no terms nothing is granted, and an opt-in is only recorded. Grants never expire (`expires_at` stays NULL) until O12 gives terms a length and an expiry job; a wagering multiple of 0 converts on the next stake, not at once.
  - One active grant per player: a grant whose bonus is spent stays active until its wagering is met, and a bonus code is refused meanwhile ("This bonus code can't be used").
  - The bonus share of a payback goes to bonus while the player holds an active grant, and to cash once it has converted. Paybacks and un-voids read the grant active at that moment, not the one the stake was placed under.
  - A sports stake counts toward wagering when its bet settles won or lost (never while open or cashed out); a casino stake counts at its debit. A stake older than the grant doesn't count.
  - The welcome offer comes only with the first credited online deposit: one under the minimum, or before its terms exist, loses it for good. A counter top-up never grants it.
  - Casino rollbacks now repay debt from their cash part, as every other credit does.
  - BN- grants and conversions don't show in the player's Movements, and the staff ledger keeps to its nine chips (no bets, rounds or bonus money).
- Selections store their market label in the language they were picked in; switching language leaves earlier picks' market text in the old language.

## Deferred minors

Each milestone's review left its minor findings as "Final: minor (deferred)" lines in the ledgers
(`.superpowers/sdd/*/progress.md`). C3–C6's are listed in `HANDOFF.md` (C3–C6's note, "Deferred minors"); M2's infra
ones are in [security.md](security.md) ("Infra hardening left").
