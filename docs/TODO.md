# To do — [BRAND] (SoussaBet)

What's left, and what waits on a person: the user's rulings and checks, the accounts, the providers. Code that is
missing or only a shortcut is in [MISSING.md](MISSING.md). Moved out of `HANDOFF.md` on 2026-12-02.

## Next

- **S9**, M2's live steps and the staging checks, once the accounts exist: its prompt is in `HANDOFF.md` ("S9").
- **Rule on** what's still open in [MISSING.md](MISSING.md)'s "Found in the code on 2026-12-02" list: the database dump and read-only role beside the worker, the R2 adapter (S9).
- **Rule on "one device" before opening (2026-12-07):** it's still on by default (`signIn.oneDevice`) and a second
  device needs an SMS code, so without an SMS provider (O5) nobody, staff included, can log in on a second device while
  the first is still logged in. Either connect SMS first or turn "One device per account" off in the owner's Settings.
- **Check "One IP per device" is off** in the owner's Settings on any database where the sign-in settings were saved
  before 2026-12-07: the new default (off) doesn't replace a saved value. The dev database wasn't checked (stopped).
- **Get CI green before the first deploy:** two backend tests fail, see [MISSING.md](MISSING.md), "Failing tests".

## What's left

**Backend (next):** M1 and M3–M10 are done (M10 offline, virtuals dropped, 0011 tested and the full suite green in S1), M2 is written offline. M11, sports and in-play, is done offline: 11.1 (feed) and 11.2 (0012_sports, approved) in S2, 11.3 (ingestion and the price bus) and 11.4 (the price cache, the catalog and the live stream) in S3, 11.5 (bet placement) and 11.6 (settlement and resettlement) in S4, 11.7 (cash-out, the bets list, wallet and bet events) and 11.8 (the sports pages, slip, My Bets and the real wallet on the API) in S5, and the end-of-M11 review (three Important fixes), Go 1.27.4, the full suite and the coverage gate in S6. 11.4 Step 1 and 11.8 Step 5 wait for staging. M12, promotions, is done offline in S7 (0013_promos, the bonus wallet, wins and give-backs split by the stake's cash/bonus share, the promotions page and the deposit bonus code on the API, the review with three Important fixes, the full suite and the coverage gate); its bonus terms wait for O12. The casino demo limit (2026-11-25, 0014) was replaced on 2026-11-28 by C2's play money (0015 drops its table). Casino extras (2026-11-28): C1 and C2 are done (C2's Critical bug fixed 2026-11-29). C3–C6 are done: code committed 2026-11-29 (`744a904`, `890f721`, `18ea11e`, `0f1f4fb`; migrations 0016 and 0017 approved), end checks passed 2026-11-30 (the cover gate, the full frontend gate and build, the Docker browser checks) after one fix to the reports' trend chart (`f363c45`; docs `f855ff7`), and the backend suite and golangci-lint rerun green at `f363c45`. The poster images wait for the user. Of the five small things seen in passing outside C3–C6, four were fixed on 2026-12-02 and the dock one wasn't reproduced (docs/MISSING.md, "Seen in passing"). For the backend milestones, next is S9 (HANDOFF.md), once the accounts exist. M2's live steps (HANDOFF.md, Session 11, "Live steps left") wait for the accounts, [DOMAIN], the staff emails, the age key and the Grafana stack. Until then staging isn't live, which the plan index expects by the end of M2. Session 22's code is committed (`2659bc4`, `6918f75`, `7549a62`, `1c1d473`), S1's is `a35fded`, S2's and part of S3's are `42427c5`; the rest of S3 and S4, and S5 up to `f40fe8e`, are in `e3c81e5`–`f40fe8e`; S5's last frontend changes and S6's fixes and Go bump are in `667977f`. S8 ran early, beside S5 (the user's choice): M13's docs and infra parts are done, and its code parts (compress, govulncheck clean, the authorization matrix, the two drill tests, the upload-url limit) were done in a second run beside S7. M13's other tasks wait for staging, the accounts and the owner (the ledger says what each waits for).

**Frontend follow-ups** (independent of the backend; each frontend screen also gets wired to the real API in its backend milestone):

0. **Session 9's code is committed** (the user committed it mid-session: `c5765da`, `db9e2c5`, `405474e`, `7ba0997`, `8ec2dbf` = all of it); only HANDOFF.md's session 9 notes were uncommitted. Ask the user to try it (`npm run dev`, demo logins in `frontend/README.md`) and confirm the choices listed under "Session 9 choices" below. The new strings (Terms/Privacy/Help, sign-up errors, success messages) need the same FR/AR review as item 3.
1. **Real-iPhone check of session 7** (only the user can do it; a few minutes in Safari). Sessions 5 and 6 passed on the user's iPhone. Now: the bet slip sheet follows a drag started anywhere on it, rests halfway down the screen after a slow drag, goes back up on a flick up and closes on a flick down, and taps on its buttons and Singles/Multiple still work; the back-office drawer closes on a swipe toward its edge (from the right in Arabic) and still scrolls vertically in landscape; the stars drift smoothly on Home, Promotions and log in (watch for stutter or battery drain on an older phone); Promotions' "Key terms" slide open and shut. The reduced-motion versions weren't seen in a browser either (the DevTools tools here can't emulate `prefers-reduced-motion`): with Reduce Motion on, the stars should stand still and panels only fade.
2. **Commit** the rest of HANDOFF.md's session 7 update once the user agrees (the code is already in `ee78a50` and `e23d03a`, see HANDOFF.md's Git section). Ask the user whether `frontend/public/LOGO.ai`, `LOGO.psd` (4 MB) and `LOGOsvg.svg` belong in `public/`: everything there is copied into `dist/` and served publicly, so the design sources would ship with every deploy. (Session 11: `public/.assetsignore` now leaves them out of the Cloudflare deploy, which isn't yet confirmed live; the question of moving them out of `public/` is still open.)
3. **French and Arabic review:** Claude wrote all player, account and sign-up translations; no native speaker has read them. Session 3 added `player.shell.logIn` (FR "Connexion", short for the phone top bar), `player.liveCasino.seatsFreeShort`, `auth.signup.header`, `auth.signup.close`, `backOffice.menu` and `backOffice.closeMenu`; session 4 added `auth.signup.almostThere`, `almostThereIntro`, `dailyCashback` and `admin.counter.rules`, `rulesText`, `codesWaiting`; session 6 added `player.bet.closeSlip`, `player.wallet.code.cancelTitle`, `cancelBody`, `keep`, `account.safer.notNow`, `account.safer.break.confirmTitle`, `confirmBody`, `confirm` and `account.safer.exclusion.confirmTitle`, `confirmBody`, and shortened French `backOffice.resetPassword` to "Réinitialiser". Also ask whether Arabic should show "18+" (now everywhere) or "+18".
4. **Flaky test:** see HANDOFF.md's Git section; if it happens again, raise the `findBy*` timeout in `LoginPage.test.tsx`. (Session 4: one run, passed, but slow — 54 s. Session 5: one run, passed, 48 s. Session 6: one run, passed, 13 s. Session 7: one run, passed, 21 s.)
5. **Confirm with the user** the small desktop differences session 4 left on purpose (listed in HANDOFF.md, "Where things stand"), especially the drawer total on one row and the shorter cash-out warning, and the choices listed under "Choices made while building the player side" below. None of them blocks anything.
6. The "UI kit" design screen isn't a product page; its pieces live in `frontend/src/shared/ui/`.

## Session 9 choices (check with the user)

- **Demo state lives in memory** and resets on reload; nothing persists to the mock API (sign-in/mock logic untouched, as asked). New admins/players don't join the Admins/Players lists; the counter, wallet and slip do carry across their own pages.
- **Sports sport picker** got an "All" chip first (the design lights Football while listing every sport, which a working filter can't do). Top leagues start unlit.
- **Counts follow the sample** where a filter needs them to (Live casino "All tables 8", not the design's 38; casino/promotions/history chips counted from data). Back-office chips that show network totals (Accounts 1,262, Players 139) keep them and filter the sample rows.
- **Reports offer only the periods their sample supports:** SA Gaming, Game details and admin Games drop "Today" (the sample has fortnight totals only); SA Transfers' "Today" uses each counter's day so far; admin Transfers' "Today" adds the day's rows.
- **My bets' sample bets moved from 7 Oct to 17 Oct** (they include today's live matches; the default "Last 7 days" filter would have hidden them), and four settled bets were added so Settled isn't empty.
- **Sign-up terms box now starts unticked** (consent must be given, not pre-ticked; the design shows it ticked).
- **Withdraw:** cash makes a cash-out code (as designed); card, mobile and bank pay out straight away with a confirmation (not designed). The cash-out code page shows "No cash-out code right now" until one exists.
- **Cash-out offer** for a bet placed during the visit is the stake less 5% (made up).
- **Favourites** start with Crash Kennel only (the lobby design); the game page's heart is no longer always filled.
- **Virtual sports** other than football got invented race cards and basketball matches (`[Rider]` placeholders for speedway).

## Choices made while building the player side (check with the user)

- **Provider name:** the original images say "Football by Altinara" and "Live data by ALTINARA". Providers are an open decision, so the build shows `[Provider]` instead.
- **"Set deposit limits"** in the Sports image's "Stay in control" card contradicts the no-deposit-limits rule; it now reads "Set a loss limit, take a break or turn on reality checks". The Wallet design's "Per deposit: [MIN] – [MAX] TND" line was kept (a per-transaction payment range, not a responsible-gambling limit) — confirm.
- **Safer gambling:** only "Take a break" is designed open. Loss limit, Reality check (30/60/120 min), Self-exclusion (6 months / 1 year / 5 years) and Get support got minimal content; support shows a new `[SUPPORT LINE]` placeholder.
- **Terms, Privacy and Help** (`/terms`, `/privacy`, `/help`) exist since session 9, but their legal text, support line and email are still `[PLACEHOLDERS]`: the user supplies them before launch.
- **Phone bet slip** isn't designed (brief §07). Below 1024px the side column's slip is hidden and `PhoneBetSlip` shows a bar above the dock that opens the slip in a bottom sheet (session 6, AUDIT.md 4) — on Sports, In-Play and Virtuals. The user kept this design in session 7, along with the confirmation wording and all 31 text sizes.
- **Odds disagree** between the phone and desktop Sports designs (e.g. Espérance 3.90 / 7.25 vs 4.20 / 7.50); the desktop figures are used everywhere.
- **Game pages:** every casino tile opens `/games/<slug>` with the Bulldog Bonanza layout and that game's name; live tables link to the live casino or the game page as in the designs.
- **Withdraw warning** uses the desktop wording ("cancels today's cashback"); the phone design says "tomorrow's".
- **Account menu on desktop:** `/account` works at any width (desktop avatar links to Personal details).

Session 3 (phone layouts), also to confirm:

- **Log in on phones** keeps the "Mobile number" field with the +216 prefix. The phone design shows "Phone number or email", but sign-in is mobile-only and its logic is off limits. It also keeps "Forgot password?", the "New here?" divider and the 18+ line inside the card.
- **Language picker** sits at the bottom of the log-in and sign-up pages on phones. The phone designs show none, but otherwise there's no way to switch language there.
- **Casino lobby on phones** keeps the "Casino / Live casino" switch from the Live casino design, because the tab bar has no Live casino tab.
- **My bets on phones** keeps the "All" tab and the stake / cash-out block on collapsed bets; the phone design shows "Open · Settled" and a collapsed bet with only its pick.
- **Counts differ from the phone images** (In-Play "All 24", Live casino "All 38" vs the build's own sample data); the build counts its own sample matches. "All tables" on phones reads "All tables 38", not "All 38".
- **In-Play on phones:** the live dot sits next to the clock (shared `MatchRow`), not left of the teams as in the phone design.
- **Game on phones** shows the sample balance in its header even when signed out, like the other player pages.
- **Sign-up on phones:** the red strip keeps the full offer text ("… — or pick the casino offer instead").
- **Back-office dock** shows each role's first four pages (owner: Overview, Add funds, Send funds, Network; super admin: Overview, Send funds, Admins, Transfer report; admin: Counter, Create player, Players, Transfer report); the rest are in the hamburger menu. There are no back-office phone designs, so this is a guess.
- **Two-row player header** between 1024px and 1400px (no design covers those widths).

## Still open with the user

The full, numbered list is the description's §15 (O1–O19). The main ones:
- **Licence and regulator (O1):** left for the end by the user; blocks only go-live.
- **Which providers:**
  - O3 odds feed: decided to buy one; vendor not chosen
  - O4 game aggregator: decided; vendor not chosen
  - O5 payment and SMS providers
- **Cashback:** whether cancelling a cash-out code brings back that day's cashback (O8), and whether sports count by placement or settlement day (O10).
- **Reality check (O11):** whether the reminder counts as the removed session timer.
- **Verification:** the real deadline (31 Oct is a placeholder) and what it blocks (O9); who reviews proof of address (O7).
- **Password resets (O6):** automatic, or a queue for the account team.
- **Domain and staff emails for Access (O18):** the sign-in method is decided (email one-time PIN, session 11) and the owner's address is set (2026-12-07, in `deploy/terraform/cloudflare/staff.auto.tfvars`). Still missing: the domain, and any other staff's addresses.
- **Players outside Tunisia (O16):** the WAF rule exists, switched off (`geo_block_outside_tunisia`) until the user decides.
- **Accounts (session 11):** Cloudflare Business, OVHcloud (with vRack), GitHub Actions (environments, secrets, variables), the Grafana Cloud EU stack and the age key. M2's live steps wait for them.

Answered in session 10: online sign-ups pick their counter (O-brief). Hosting, the Cloudflare plan and the staff address (O19) are decided.

Raised during the build:
- The rules let the owner force "choose your own password at next sign-in", but players can't otherwise change their own password. The plan follows that (Task 4.10).
- The "sign the first device out" mode's SMS-code screen and the staff 2-step code screens are new frontend screens in Task 4.12.
- Owner RTP control was built in session 8 (`/owner/rtp`). In the backend, the owner picks among each game's certified RTP variants through the aggregator (Task 10.6); it may need regulator approval.
- **Casino extras (C3–C6):** the four poster images (made by the user from the spec's §5 prompts; `05-posters.md` names the files); whether a jackpot prize stays paid when the aggregator later rolls its stake back (today it does); whether the counter drawer rule (HANDOFF.md, C1's note) stays.
- Arabic uses Western digits (`ar-TN`), which is normal in Tunisia; confirm with the user if they want Eastern Arabic digits.
