# Architecture — [BRAND] (SoussaBet)

How the product is built and the rules that keep it consistent: the user's decisions, the screens, the frontend's
structure and conventions, the designs and the development environment. Moved out of `HANDOFF.md` on 2026-12-02.
The backend's design is `docs/superpowers/specs/2026-10-31-backend-description.md` (its §2 overrides `Screens.md`
§04), its build plan `docs/superpowers/plans/2026-10-31-backend/00-index.md`, and the casino extras' design
`docs/superpowers/specs/2026-11-28-casino-jackpot-demo-cashout-design.md` (its §3 jackpot grows with stakes since the
player site refresh, `docs/superpowers/specs/2026-12-05-player-site-refresh-design.md` § B; § C adds the 100,000 TND
monthly maximum winnings, `internal/maxwin`). Security decisions are in
[security.md](security.md).

## Decisions the user made

- Translations: **EN / FR / AR**, Arabic right-to-left.
- Mobile is **responsive web**, not a native app.
- ~~**Frontend only** — don't touch the backend; the sign-in logic and fake API stay as they are.~~ **Replaced on 2026-10-31 (session 10):** the backend is now in scope, following the plan in `docs/superpowers/plans/2026-10-31-backend/`. The fake API (MSW) stays for frontend tests and UI work until each screen is wired to the real API (each milestone's last task).
- ~~Screens are static, styled pages with no logic~~ — **replaced on 2026-10-23 (session 9):** the user asked for "every button, every link and every function" to work, and for pages behind dead buttons to be built. Every control now acts on **in-memory demo state** in the browser (no backend, the mock API and sign-in untouched): filters filter, forms validate and confirm, money moves between balances, reports export CSV. Everything resets on reload.
- The player's own pages (`/account/*`, `/my-bets`, `/wallet*`) need a signed-in player (`RequireRole role="player"`, since 2026-12-06, when they all load real data): a signed-out visitor goes to log in, then back to the page. The support line stays public on `/help`.
- **Don't commit** until the user asks. (The user commits and pushes themselves; see `HANDOFF.md`, Git.)
- **Phone layouts follow the `Mobile/` designs**, not a squeezed desktop page (session 3; the user chose "match all phone designs" over bug fixes only).
- **Phone dock (bottom tab bar) on every page except log in and sign-up** — including the game page (whose design shows none) and the back office. Forgot password counts as part of log in.
- **Back-office sidebar becomes a hamburger menu on phones** (below 1024px).
- **Amounts in millimes** (session 10): TND shown with 3 decimals; the backend should store whole millimes. Typed amounts are read by the app's language ("12.500" = 12.5 in English, 12 500 in French/Arabic); the user kept this rule.
- **Backend: Go + PostgreSQL** (session 10, chosen over Rust and TypeScript). **Hosting:** EU is fine as long as data is encrypted.
- **Backend choices on 2026-10-31** (all in the description's decisions log):
  - odds, live scores and results come from a **bought data feed**, with automatic settlement
  - casino, live casino and virtuals come through a **game aggregator** (seamless wallet: the money stays with us)
  - online sign-ups **pick their counter**
  - **one launch** with everything
  - staff use **`office.[DOMAIN]` behind Cloudflare Access**
  - **Cloudflare Business** plan
  - **OVHcloud France** hosting
  - plan execution **Native** (superpowers:executing-plans)
- **Daily cashback 10 %, jackpot stake share 10 %** (2026-12-07): the cashback rate is the default in `settings.Defaults()` and written out in the player texts (`i18n/*/{player,account,auth}.ts`), so a new rate in Settings needs the texts changed too; nothing is paid until the owner sets the payout time. The jackpot page's "Stake share" starts at 10 (its maximum); the owner can lower it for each week.
- **Virtuals dropped** (Session 22, 2026-11-23): no game kind, cashback product or feed (O14 closed). The casino is casino and live casino only. The page `/virtuals` came back on 2026-12-06; since 2026-12-07 it only says "Coming soon" (the user's choice: no invented matches or prices in production).
- ~~**Casino demo** (2026-11-25, spec D14): for signed-in players only (visitors and staff can't open it), 3 minutes per game and Tunis day, counted only while the game page is on screen. The limit is a constant (`demoLimit` in `backend/internal/casino/launch.go`), not a setting.~~ **Replaced on 2026-11-28 (C2):** each signed-in player gets 100 TND of play money per Tunis day for demo games instead (migration 0015 drops the 3-minute table).
- **RTP** (Session 22, 2026-11-24): the owner's network-wide target is pushed to every game without its own choice (the certified variant nearest the target inside the guardrails); a failed push stays unshown until the O4 adapter.
- **Only the owner adjusts RTP** (2026-12-02): super admins can't change it at all, so the page's "Super admins can adjust" toggle is gone. "2-step approval" is saved with the RTP section: while it's on, every RTP save (turning it off too) needs the owner's authenticator code; it's off until the owner turns it on.
- Security and legal decisions (no CIN or ID checks, counter cash-outs, forgot password, legal side last, second device) are in [security.md](security.md).

## Screens and routes

| Area | Screens built | Routes |
| --- | --- | --- |
| Sign-in | Log in (incl. "signed in on another device"), Forgot password | `/login`, `/forgot-password` |
| Owner | Overview, Add funds, Send funds, Network, Accounts & passwords, Ledger, Settings | `/owner/*` |
| Super admin | Overview, Send funds, Admins, Create admin, Transfer report, Gaming report, Game details, Ledger | `/super-admin/*` (`admins/new`, `gaming/:game`) |
| Admin | Counter: Top up / Cash out / Cash-out code, Create player, Players, Transfer report, Games report | `/admin/*` (`counter`, `counter/cash-out`, `counter/code`) |
| Player | Home, Sports, In-Play, Casino, Live casino, Virtuals (coming soon), Promotions, Game, Terms, Privacy, Help, My bets, Wallet (Deposit, Withdraw, Cash-out code), account menu, Personal details, Verification, Transfer history, Game history, Safer gambling, Security, Notifications | `/`, `/sports`, `/in-play`, `/casino`, `/live-casino`, `/virtuals`, `/promotions`, `/games/:slug`, `/terms`, `/privacy`, `/help`, `/my-bets`, `/wallet`, `/wallet/deposits/:ref`, `/wallet/withdraw`, `/wallet/cash-out-code`, `/account` + `/account/*` |
| Sign-up | Create account 1 · 2 · 3 | `/signup`, `/signup/details`, `/signup/verify` (in `AuthLayout`, whose header switches to "Already a member? Log in") |

## How the player side is put together

- **Shell:** `src/layouts/PlayerLayout.tsx` — desktop header (lg+) with the 6-item nav, balance tile, Deposit, My bets and Account avatar when signed in, Log in / Join now when signed out (two rows below 1400px); a phone top bar and the 5-tab dock below lg; footer with 18+, licence line and links. The language picker sits in the desktop header and, on phones, in the footer.
- **Dock:** `src/layouts/Dock.tsx` — the fixed phone tab bar, shared by `PlayerLayout` (Home, Sports, In-play, Casino, My bets) and `BackOfficeLayout` (each role's first four pages). A page under it needs `pb-[calc(70px+env(safe-area-inset-bottom))]` below lg (both shells set it).
- **Back-office shell:** `src/layouts/BackOfficeLayout.tsx` — lg+ keeps the sidebar; below lg a sticky top bar with a hamburger that opens the same sidebar content in a `<dialog>` drawer (`showModal()` gives focus trapping, Esc and the backdrop). The drawer's content stays mounted so it can slide out; jsdom hides a closed `<dialog>`, so tests still see one copy of each link.
- **Account pages:** `src/layouts/AccountLayout.tsx` — profile card + section nav on desktop (hidden on phones, which use `/account` as the menu and get a "‹ Account" back link). It also exports `PlayerTitle`, the big page title used across the player side.
- **Shared pieces:** `features/betting/` (`OddsButton`, `MatchRow` with the live / finished / not-started dot, `BetSlip`, which shows "Log in to place bet" when signed out, and `PhoneBetSlip`, its bar and bottom sheet on phones), `shared/ui/Confirm.tsx` (asks before an irreversible action), `features/casino/GameCard.tsx` (`GameCard`, `FavouriteToggle`, `CashbackCard`, `LivePill`, `TableArtwork`), `routes/player/Wallet.tsx` (`WalletHeader`, `WalletTabs`, `MethodCard`, `SummaryLine`), `routes/auth/Signup.tsx` (`SignupShell`), `shared/ui/Choice.tsx` gained `Switch` and `ChipGroup scroll`.
- **Sample data:** none ships (2026-12-07): every page reads the API. It lives only in the fake API (`src/mocks`, dev and tests) and in `soussabet seed --demo`, which refuses to run in production.
- **Translations:** new sections `player` and `account`, plus `auth.signup`.
- **Phone vs desktop:** one route per screen. Session 3 rebuilt the phone layouts to follow `Mobile/` instead of a squeezed desktop page. Where they differ, the page either reorders with `order` classes or renders both versions and hides one (`md:hidden` / `max-md:hidden`, `lg:` on the game page). Per screen:
  - **Casino:** search → red category chips → jackpot → games; the cashback card moves below the games.
  - **Live casino:** two tables per row with smaller artwork (`TableArtwork` scales below `sm`), the latest five rounds, and no visible title.
  - **In-Play:** one "Live now" card instead of league groups.
  - **My bets:** status as a coloured line under each selection, and stake · odds on one row with the return.
  - **Promotions:** shorter banners; two cards only, cashback and the weekly jackpot (2026-12-07).
  - **Game history:** totals above the chips, coloured.
  - **Game:** `PlayerLayout` drops its phone top bar on `/games/*` and `GamePage` draws its own header with back, title and balance. The dock stays (user decision, although the game design shows none).
  - **Log in:** close ✕ and "Create account" up top, the mascot above the card, the language picker at the bottom.
  - **Sign-up:** `SignupShell` draws an app-style header with close, step and a progress bar, a thin red strip, no card, and the buttons pinned to the bottom; `AuthLayout` hides its own header on sign-up phones.
- Expanding panels (game "How to play", safer gambling tools, bet selections) are native `<details>`. No React state was added.

## Conventions (these prevent most bugs)

- **New screen:** default-export a component from `src/routes/<area>/XxxPage.tsx` and add `load: () => import('@/routes/<area>/XxxPage')` in `src/app/router.tsx`. Pages load lazily.
- **Text:** never hard-code UI text. Add keys to `src/i18n/en/<section>.ts`, then the same keys to `fr/` and `ar/`. FR and AR are typed `typeof en…`, so a missing translation fails `npm run typecheck`. Add a new section to all three `index.ts` files. Player work should get new sections such as `player` and `account`.
- **No plural rules:** write number-neutral phrasing, especially in Arabic (`'اللاعبون: {{count}}'` rather than a sentence that changes with the number).
- **Money and dates:** use `useFormat()` (`src/i18n/useFormat.ts`): `money()`, `amount({ cents, signed })`, `dateTime()`, `date()` ("17 Oct 2026"), `dayMonth()` ("17 Oct", where a design shows no year), `time()`, `percent()`, `count()`. Everything is shown in Tunisia time (store sample times as UTC ISO; Tunis = UTC+1). Players get `cents: true` (3 decimals, millimes); odds and RTP points use `digits: 2`. Read typed amounts with `f.parse(text)`, never `Number()` or a bare `parseAmount`: it knows the language's decimal separator.
- **Right-to-left:** use logical classes (`ms-/me-/ps-/pe-`, `start-/end-`, `text-start/text-end`, `border-s/e`), never left/right. Wrap phone numbers, IPs, masked digits and tokens like "1.85×" in `ltr()` (`src/shared/lib/bidi.ts`), or give a badge `dir="ltr"` ("18+", multipliers) — otherwise Arabic shows "+18" and "×10". Arrows in sentences come from `t('backOffice.arrow')` (→ / ←). `Icon` flips `arrowRight`, `chevronLeft` and `chevronRight` automatically.
- **No logic:** selection controls are native radios and checkboxes styled with CSS (`ChipGroup`, `Segmented`, `QuickPicks`, `RadioCard`, `Toggle`, `CheckChip`), so they switch without state. Buttons default to `type="button"`, and forms don't submit.
- **Tailwind:** never override a component's height, padding, radius, gap or text size through `className`. `cn` (`src/shared/lib/cn.ts`) is a plain join, not tailwind-merge: two classes for one property at the same breakpoint both land, and which one wins is unpredictable. Use the size props instead (`Button size="sm|md|lg|xl"`, `Checkbox compact`, `TextField compact`, `SelectField large` beside full-size text fields, `OddsButton stacked`, `QuickPicks columns`), or add a variant. Toggling display: write `cond ? 'hidden' : 'flex'`, not `'flex', cond && 'hidden'`.
- **Buttons** (`buttonClass`): heights are minimums (`min-h-*` plus a little padding), so a long French or Arabic label wraps onto a second line instead of spilling out. Keep labels in tight rows (the phone top bar) short instead — the bar uses `player.shell.logIn` / `player.shell.join`.
- **Press, glass, safe areas (session 5):** anything tappable gets `press` (`shared/ui/styles.ts`) plus an `active:` colour (the colour is what reduced-motion users see); the shared controls already have it. Touch targets are 44px — grow a smaller control's hit area (`::after`, or `min-h-11` with negative margins) rather than its look. Bars that content scrolls under use `.bar-glass`, never `bg-ink`. Anything fixed or sticky to a screen edge pads itself with `env(safe-area-inset-*)` (physical left/right, on purpose). Draw the mascot with `Mascot` (`shared/ui/Logo.tsx`), not an `<img>`.
- **Type, dialogs, confirmations (session 6):** text sizes come from the `@theme` scale in `index.css`: `text-15`, never `text-[15px]` (add a token if a design needs a new size). A `<dialog>` gets `dialog-motion` plus `dialog-from-start`, `dialog-from-bottom` or `dialog-pop`, and its own `fixed` position and `z-30`; keep its content mounted. An action that can't be undone goes through `Confirm`. A page with a bet slip renders `PhoneBetSlip` last, outside any grid (a fragment sibling), so it can stick. Anything dragged by a finger (sheet, drawer) uses `useDrag` (`shared/lib/useDrag.ts`, session 7), with `touch-action` set so the browser leaves that axis alone.
- **Chips:** `ChipGroup` is white when selected (UI kit). `tone="brand"` makes it red (Casino, Live casino, In-Play designs); `tone="phoneBrand"` red on phones only (Game history); `dots` adds the radio dot (Safer gambling "Break length").
- **Phone overflow traps** (each widened a whole phone page in session 3): an `sr-only` element is `position: absolute`, so inside a scroller it needs a positioned ancestor (`.data-table` is now `relative`, `ChipGroup` labels are `relative`); a `<fieldset>` defaults to min-content width (now reset in `index.css`); a flex item that contains an `<input>` needs `min-w-0` itself, not just on the input. An ancestor with `overflow-hidden` stops `position: sticky` working — use `overflow-clip` (`AuthLayout`).
- **Reuse before writing:** `Card`, `CardHeader`, `ListCard`/`ListRow`, `FormSection`, `StatTile`, `BalanceTile`, `Tag` (tones incl. `danger`, `small`), `StatusDot`, `SearchField`, `SelectField`, `AmountField`, `OtpField`, `TextField`, `PasswordField`, `Alert`, `GameArt` (stripes/split/dots/bars/ring/dark), the `.data-table` CSS class (with `tfoot` totals and `tbody th` row headers), `PageHeader` (`back`, `crumb`), `PageBody`, `Mascot`, `press`, `Confirm`, `LedgerTable`, `SendFunds`, `ReportControls`; on the player side `PlayerTitle`, `OddsButton`, `MatchRow`, `BetSlip`, `PhoneBetSlip`, `GameCard`, `CashbackCard`, `WalletHeader`, `MethodCard`, `Switch`, `ChipGroup scroll` (see above).
- **Response limits are enforced in the browser:** `npm run gen:api` turns openapi into zod checks the frontend runs
  on every answer, so a `maximum`, `enum` or `required` on a response field rejects real values (C2 capped a balance
  at its starting amount and broke demo play). Type balances and amounts as `#/components/schemas/Millimes`.
- **Sample data:** never in a page or anything that ships; only in `src/mocks` (from the openapi examples) and the tests.

## Reading the designs

- Canvas (private to the user's Claude account): https://claude.ai/artifact/GdNkXrFjeBTAYWD7NehsnQ. Use the Artifact tool, `action: "read"`, `paths: ["project/DeskCasino.dc.html", …]`. Treat the files as a visual spec, not code to copy.
- Picture-only screens and full-page references are in `Desktop/Player/`, `Desktop/<Role>/` and `Mobile/`.
- The `.dc.html` files repeat the site header, footer and sidebar on every page. Last session used this throwaway Node script (save it outside the repo; run `node condense.mjs <folder> <file>…`) to print only a screen's own markup:

```js
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
const dir = process.argv[2]
for (const name of process.argv.slice(3)) {
  let s = readFileSync(join(dir, name), 'utf8')
  s = s.slice(s.indexOf('<x-dc>') + 6, s.indexOf('</x-dc>'))
  s = s.replace(/<helmet>[\s\S]*?<\/helmet>/, '')
  s = s.replace(/<aside style="flex: 1 1 240px[\s\S]*?<\/aside>/, '[BACKOFFICE SIDEBAR]')
  s = s.replace(/<aside style="flex: 1 1 260px[\s\S]*?<\/aside>/, '[ACCOUNT SIDEBAR]')
  s = s.replace(/<header style="background: #050506[\s\S]*?<\/header>/, '[SITE HEADER]')
  s = s.replace(/<footer[\s\S]*?<\/footer>/, '[SITE FOOTER]')
  s = s.replace(/<svg[^>]*>([\s\S]*?)<\/svg>/g, (_, inner) => `<svg>${inner.replace(/\s+/g, ' ')}</svg>`)
  s = s.replace(/font-family: 'Big Shoulders', sans-serif; font-weight: 900;/g, 'DISPLAY;')
  s = s.replace(/ ?(font-family: inherit|box-sizing: border-box|cursor: pointer|text-decoration: none|font-variant-numeric: tabular-nums);?/g, '')
  console.log(`\n===== ${name} =====\n${s.trim()}`)
}
```

## Environment notes

- Windows 11, Node 22, inside OneDrive. Syncing `node_modules` is slow and can lock files; moving the repo out of OneDrive would help.
- Run with `cd frontend && npm run dev` (http://localhost:5173), which uses the fake API in `src/mocks`. To switch language, use the picker in any header, or set `localStorage.language` to `en`, `fr` or `ar`.
- Browser checks: Chrome DevTools emulation at `390x844x2,mobile,touch` gives a true phone width; a resized Windows window won't go below about 500px. In session 3 the DevTools browser restarted every 20–30 minutes (page ids change; call `list_pages`), changing emulation reloads the page, and `take_screenshot` hangs unless the tab was just brought to the front (`select_page` with `bringToFront`). Switching language without a reload works by setting the language `<select>`'s value and dispatching `change`. To reach the back office, `POST /api/auth/login` with a demo login from the page, then load the role's home. Check 1440px layouts with a viewport screenshot or measurement, not `fullPage`: a full-page screenshot hides Windows Chrome's 15px page scrollbar, which takes width from the content (that hid two session-4 bugs). In session 5 `take_screenshot` also hung a few times even after `bringToFront`; measuring with `evaluate_script` works when it does. In session 6 the DevTools window dropped to about 2 frames a second whenever it wasn't the front window, which froze CSS transitions mid-way (they report `running` at 0ms): call `select_page` with `bringToFront` right before any script that samples motion, and count `requestAnimationFrame` ticks in the same script. A scripted pointer can't take pointer capture; stub `setPointerCapture` to drive the bet slip sheet's drag. There's no way here to emulate `prefers-reduced-motion`.
- A "GateGuard" hook in this Claude Code setup asks for a short statement of facts before the first shell command of a session, before the first file written in each new folder, and before the first edit of an existing file. Auth paths, test files and HANDOFF.md ask every time. Give the facts (who calls the file, that nothing else does the job, the user's instruction) and retry; for edits it also wants a Grep/Glob search of the callers first. In session 4 it refused every file's first edit once, even with the facts already in the same message; in a parallel batch only that first edit is refused and later edits to the same file go through, so send each file's first edit on its own.
- **Backend on Windows (sessions 10–11):** Go in `C:/Program Files/Go/bin`; dev PostgreSQL on 127.0.0.1:5433 (`deploy/compose/dev.yml`; a native PostgreSQL service owns 5432); no `make`, so run the Makefile's commands directly. Local Go tests run without `-race` (32-bit MinGW gcc); CI keeps it. Terraform, Ansible, sops, promtool, shellcheck, actionlint and the rest run from the pinned Docker images in `backend/TOOLS.md`. The deploy test is `bash deploy/scripts/deploy_test.sh` from the repo root, with Docker Desktop running (it starts and stops the dev PostgreSQL).
- **Session 21:** Docker Desktop wasn't running at the start (start `C:/Program Files/Docker/Docker/Docker Desktop.exe`); a new database connection on Docker Desktop takes about a second, which can look like a deadlock in timing tests (warm the pool first). There's no Python here: edit with the tools, `sed` or `awk`. The pool's `statement_timeout` is 5 s, so a test that holds a lock longer than that ends the waiting queries.
- **Stale dev server:** a `vite --port 5173 --strictPort` started at 15:37 on 2026-10-31 by the M1 session was still holding port 5173 in session 11. Claude wasn't allowed to stop it, so the user should close it. Session 11's dev check ran on 5174.
- Playwright browser checks: after an action, re-read the page and take a screenshot. A snapshot taken straight after
  a click can be stale, and it also lists elements hidden behind a game iframe. `Segmented` radios are `sr-only`:
  click the label (`label:has(input[value="real"])`), not the input.
- Player pages send a signed-in back-office account to its own home. To check them after a back-office check, `POST /api/auth/logout` first.
- Claude Code can stop background processes, including the dev server, when the machine runs low on memory. If that happens, tell the user and restart it only when they ask.
- Sideways-overflow trap: a CSS-only radio/checkbox (`sr-only`, which is `position: absolute`) inside a horizontal scroller widened the whole phone page until its `<label>` got `relative`. `Choice.tsx` now does this; keep it for any new control like that.

## Frontend platform limits

- About 700 KB of JavaScript (~220 KB gzip) loads up front: `index` 405 KB, a shared chunk (named `styles` since session 5; `Icon` before) 159 KB, and `useFormat` 139 KB, which carries all three language dictionaries. Lazy-load the FR and AR dictionaries; screens themselves already load per route.
- Dialog exit motion needs CSS `overlay` (Chromium). In Safari and Firefox a closing dialog leaves the top layer at once: its backdrop vanishes, and the dialog itself should still slide or fade out because it has its own fixed position (not seen on those browsers). `<details>` height easing is Chromium-only too.
- The drifting stars repaint their SVG every frame (Chrome doesn't composite SVG children separately). Desktop Chrome held 130+ fps on Promotions; an older phone may feel it. Session 8 went from 20 to 34 stars with a wider, faster drift: at 4× CPU throttle on a 390px Promotions page, 20 and 34 moving stars measured the same (~115 fps, noisy; 142 with the stars still), so the cost is the repaint itself, not the star count. If a phone feels it, move each star into its own HTML element so the drift is composited (a `container-type: size` box can reproduce the `slice` fit), rather than cutting stars.
- The bet slip sheet decides whole-sheet drag versus native scrolling when it opens; rotating the phone while it's open keeps the old choice until it reopens.
- In jsdom, role queries with `hidden: true` over a whole page (looking for a closed dialog) are slow enough to time out; `PhoneBetSlip.test.tsx` selects the dialog with `querySelector`.
