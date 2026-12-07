# Casino jackpot, demo play money, cash-out, sending money, top games, RTP per player, posters — design

Date: 2026-11-28. Status: approved by the user 2026-11-28. Pieces 1 (2026-11-28) and 2 (2026-11-29) done; pieces 3–6
done: built and committed 2026-11-29 (migrations 0016 and 0017), end checks (cover, the full frontend gate, the
browser checks) passed 2026-11-30 after one fix to §6's trend chart (plan index
`docs/superpowers/plans/2026-11-28-casino-extras/00-index.md`; HANDOFF "C3–C6"). The poster images (§5) wait for the
user.

## Why

The user's list, after the questions on 2026-11-28: make the casino more engaging (a real weekly jackpot with a big
win moment, a carousel of the games people play and win on most, posters in Tunisian), make demo play feel real
(100 TND of play money a day instead of a 3-minute timer), make paying people simpler (no SMS code or document check
on cash-out; the owner and super admins can pay anyone below them) and give the owner a per-player view of returns.

The header item ("balance in the login button's place") is dropped: `PlayerLayout.tsx` already does it; the user
said to skip it.

## Order (one piece at a time, each finished and tested before the next)

1. Cash-out without SMS code or verification block; sending money to anyone below.
2. Demo play money (100 TND a day), replacing the 3-minute limit.
3. The weekly casino jackpot and its win celebration.
4. The most-played carousel and the per-player RTP report.
5. Poster slots on the site (the user generates the images from the prompts below).
6. Ledger and reports: a From–To date choice for the owner, super admins and admins, and the reports upgrade.

Before piece 1 touches `openapi.yaml`/apigen, the user commits the current uncommitted work (they said they will).

## Approaches considered

| Decision | Options | Picked |
|---|---|---|
| Cash-out verification | drop SMS code only / dev only / code and document check | **code and document check** (user) |
| Jackpot funding | house pool from a % of stakes / owner-set prize / provider jackpots | **owner sets the amount every 7 days, Minor/Major 25/75 by default** (user) |
| Jackpot win | random drop that must go by day 7 / end-of-week draw / rollover | **random drop, must go** (user), with a creative win celebration that keeps the player playing |
| Drop rule | hidden drop time per tier / per-round odds from stake and time left | **hidden drop time** (user): simple, can't be gamed |
| Jackpot money | house pays on win / pool set aside from the reserve | **house pays on win** (user): no new wallet, no reconciliation change |
| Demo | our play-money balance / provider demo without limit | **our play-money balance** (user); needs the provider's OK before launch |
| RTP per player | per-player RTP control / RTP report / stake limits | **report with min/max flags** (user). Per-player RTP control is not offered by licensed providers and breaks fair-play rules |
| Posters | drawn in-house / AI images | **AI images, the user generates them from Claude's prompts** (user); Derja in **both** scripts (user) |
| 0014 demo_time | rewrite 0014 / new 0015 replaces it | **new 0015** (user) |
| Reports upgrade | same pages for all three / trend charts / per-game and per-product / compare to previous period | **all four** (user), as piece 6 (user) |
| Charts | a chart library / hand-drawn SVG | **hand-drawn SVG** (Claude's call): no chart library is installed, and a few bars and lines don't justify one |

## 1. Cash-out and sending money

### 1a. Cash-out without verification

User decision: no SMS code at the counter, and the verification deadline no longer blocks any withdrawal.

- Counter **Cash out** (`CounterCashOutPage.tsx`, `internal/counter/cashout.go`): one step — pick the player, the
  amount, **Pay out**. The send-code endpoint and the code check go; the pay endpoint takes `{playerId, amountMillimes}`
  (with its Idempotency-Key as today) and runs `payable` then pays, in one transaction. `binding`, `codeRefusal`,
  `errSMSDown`, `errSMSCap`, the cash-out SMS template and the code TTL go if nothing else uses them.
- `cashout.CheckWithdrawable` drops the `Verifier` check for every channel (counter, cash-out code, online
  withdrawal). The `Verifier` interface, `NeverBlocked`, `player.Verifier` and the `Verifier` fields in `counter`,
  `payments`, `cashout.Codes` and `main.go` are deleted.
- `withdrawalsBlocked` leaves the player's verification answer (`player/verification.go`, openapi) and the player
  pages stop showing the blocked message. The verification page itself (steps, proof of address, owner review) stays.
- *Claude's call:* the owner's `verification.deadline` setting only existed to block withdrawals, so it leaves the
  settings, the Settings page and the `Placeholders` list.
- **Still to check (user unsure which "verify" failed):** with Docker running, try the counter Cash out, the counter
  **Check code** (cash-out code tab) and the player's withdrawal. The first goes away; a failure in the other two is a
  real bug, found with superpowers:systematic-debugging before it's fixed.
- Risk, recorded in HANDOFF.md: a cashier can pay out any player's balance without the player at the counter. The
  audit log and the counter's drawer are the only controls left.

### 1b. Owner and super admin send to anyone below

User decision: the owner can send to super admins, admins and players; a super admin to admins and players.

- `office.Send` looks the recipient up anywhere in the actor's subtree (`accounts.InSubtree` / a `Below` query
  returning the receiving wallet: a staff account's balance, a player's cash) instead of `Child`.
- Ledger: `transfer` (TX-) for every office send, players included. *Claude's call:* not `top_up`, because the
  counter's drawer, dashboard ("last top-up") and the daily `top_ups` report count `top_up` as a counter's cash in.
  A counter's own top-up flow is unchanged.
- **Take back** stays direct-children only (not asked for).
- A gift to a player opens no welcome bonus (only deposits do) and isn't a deposit for safer-gambling limits.
- `GET /api/office/send-context` keeps the direct children; the search over the whole subtree is its own route,
  `GET /api/office/recipients?q=` (name or public ID, 2–40 characters, literal, 20 results, each with its role), so
  typing doesn't refetch the balance and requests. `SendFunds.tsx` gets the search; the owner and super admin Send
  pages use it.
- As built: the player's transfer history shows money sent from above (TX-) as kind `received` ("Received").
- Audit: `transfer.send` as today, target = the recipient.

## 2. Demo play money

User decision: each signed-in player has 100 TND of play money per Tunis day for demo games; it replaces the
3-minute limit. **Done 2026-11-29** (0015, plan `02-demo-play-money.md`). The user's choices at the plan: the balance
route is `GET /api/me/demo-balance` (not `/api/games/demo-balance`), and in demo the desktop top bar also shows "Demo
balance" (the game's mode rides in the URL, `?mode=demo`). On 2026-11-29 they also chose the "Demo · balance" label
to sit over the game in demo, because the provider gets a real-mode launch.

- **0015**: drops `demo_play_time`; adds `game_launches.demo boolean NOT NULL DEFAULT false`;
  `demo_wallets (player_id, day, balance)` (a day's row starts at 100 000 millimes when first used) and
  `demo_wallet_txns (provider, provider_txn_id UNIQUE, type, player_id, round_id, amount, ref_txn_id, tombstone,
  balance_after, created_at)` for retries. Grants as in 0010.
- Launch, demo mode: needs sign-in (as today), inserts a launch token with `demo = true` and asks the aggregator for
  a **real-mode** game with that token (the provider sees normal wallet calls). Answer: `{url, demoBalanceMillimes}`.
  A break or self-exclusion still doesn't stop demo play (as today).
- Wallet calls (`casino/wallet/ops.go`): after the session lookup, a demo session goes to demo handlers — balance,
  debit (refused with INSUFFICIENT_FUNDS past the play balance), credit, rollback — that move only `demo_wallets`.
  No ledger, no `game_rounds`, no `casino_wallet_txns`, no safer-gambling check, no promos, no cashback, no jackpot.
  Same replay rules: a retried transaction ID returns its stored answer.
- The day is the Tunis day of the call (a round crossing midnight settles into the new day's balance; *Claude's call*).
- The 3-minute pieces go: `demoLimit`, `demoChunk`, `demoTime` and its route, `ChargeDemoSeconds`,
  `DemoSecondsUsed`, `DEMO_TIME_USED`, the game page's timer and its strings.
- Game page: in demo, the header shows "Demo balance" (play money, clearly labelled) instead of the real balance,
  refreshed from `GET /api/games/demo-balance` every few seconds while the game is open.
- The fake aggregator's dev page shows its win/lose buttons for demo launches too (they're real mode at the fake).
- Risk, recorded in HANDOFF.md: a real aggregator bills real-mode rounds as real play; demo play money needs the
  provider's written OK (open question O4) before launch.

## 3. Weekly casino jackpot

> Since 2026-12-05 each tier also grows with a share of the week's stakes, and the banner shows Minor/Major flip cards
> with the week's winners: `2026-12-05-player-site-refresh-design.md` § B.

User decisions: casino only; the owner sets the amount every 7 days; two tiers, Minor and Major, split 25/75 unless
the owner changes it; each tier drops on a random real-money round and must go by day 7; the house pays the winner;
a creative win moment that keeps the player playing.

### Rules

- The owner saves a week: total amount (TND) and the Minor share (25% default, 1–99). A week runs 7 days from when
  it's saved. While one runs, the owner can save the next one; it starts when the current one ends. *Claude's call:*
  a running week can't be edited (its drop times are already drawn); with no next week saved, the jackpot pauses when
  the week ends.
- Saving draws, with `crypto/rand`, a hidden drop moment for each tier, uniform within the 7 days. The drop moment
  is never returned by any API, logged or shown, the owner included.
- The first **real-money casino stake** (wallet debit, any casino or live-casino game; *Claude's call* that "casino
  only" means "not sports") at or after a tier's drop moment wins that tier. One stake wins at most one tier (the
  earliest due).
- A tier still unwon when its week ends (nobody played after its drop moment) stays due: the next real-money casino
  stake wins it, whatever the week. So every tier is always paid.
- The prize goes to the winner's **cash**, also when the stake came from bonus (*Claude's call*). No minimum stake.

### Data and money

- **0015** also adds `jackpot_drops (id, tier 'minor'|'major', amount, starts_at, ends_at, drop_at, set_by,
  won_by, game_id, won_at, ledger_txn_id, created_at)` — two rows per week — with a partial index on
  `drop_at WHERE won_at IS NULL`.
- In `debit`, after the stake is posted: a cheap read for an unwon drop with `drop_at <= now` (no lock on the common
  path); only when one is due, `UPDATE … SET won_by, game_id, won_at WHERE id = $1 AND won_at IS NULL RETURNING
  amount` claims it atomically, then a ledger posting house → player cash, new kind `jackpot_win`, prefix GR-, in the
  same transaction. A concurrent debit that loses the race gets 0 rows and moves on.
- `jackpot_win` stays out of `game_rounds` (not a game win) and so out of game history, the carousel and the RTP
  report. *Claude's calls:* the daily report counts it in `wins` (a house payout, so it lowers GGR; the `Aggregate`
  query's `wins` and `ggr` filters take `jackpot_win` too); cashback ignores it (cashback looks only at stakes and
  game wins). Reconciliation needs no change (house → cash, both existing
  wallets).
- 0015 goes to the user for schema review before it's applied, as 0010–0014 did.
- The winner gets a notification (existing notify path → SSE `notification`), type `jackpot`, with tier and amount.

### Screens

- **Owner → Jackpot** (new `/owner/jackpot`, nav entry): the running week (amounts, ends at, each tier won or not,
  winner's public ID, game and time once won), the next week if saved, the form (amount, Minor %), past weeks.
- **Casino lobby banner** (replaces "[Jackpot amount]"): Minor and Major amounts of the running week plus any due
  leftovers, from `GET /api/casino/jackpot` (public), refreshed every minute.
- **Win celebration** (shown anywhere on the player site, on top of the game frame on `GamePage`): full-screen
  overlay, a burst of coins/confetti in the brand red and gold, the tier name, the amount counting up to its value,
  the bulldog mascot, "Jackpot paid to your balance", one primary **Keep playing** button that closes it (the game
  keeps running behind) and a visible close. Pure CSS animation (no animation library is installed); with reduced
  motion it fades in with no particles. EN/FR/AR strings.

## 4. Most-played carousel and RTP report

### Carousel (casino lobby, top)

- `GET /api/games/top` (public): up to 10 enabled non-live games ranked by real-money rounds settled in the last
  30 days, each with its rounds and its biggest single win in that time. Demo play isn't in `game_rounds`, so it never
  counts. 0015 adds an index on `game_rounds (created_at)`.
- UI: a horizontal, swipeable row (scroll-snap, arrows on desktop) reusing `GameCard`, with "Biggest win: X TND".
  Hidden when there are no rounds yet.

### Per-player RTP report (owner)

User decision: each player's real return with the owner's min and max flags.

- Settings: `rtp.playerMinBP`, `rtp.playerMaxBP` (owner's RTP page; optional, no flags when unset).
- `GET /api/office/rtp/players?days=7|30|90` (owner only): per player — public ID, name, counter, rounds, staked,
  won, RTP (won ÷ staked); `flagged` when outside min/max **and** staked at least 50 TND in the period (*Claude's
  call*: one lucky spin isn't a pattern). Sorted flagged first, then by staked. Drill-down per player by game.
- Settled real-money rounds only; jackpot wins excluded.
- UI: a "Players" section on the owner's RTP page; flagged rows marked, plus the min/max fields.

## 5. Posters

User decisions: AI-generated images, made by the user from Claude's prompts; Tunisian Derja in both Arabic script and
Latin (Arabizi).

- *Changed 2026-12-06 (user):* Home's posters are banner strips the size of mbet216's (`mbet216.bet/altenar`
  slider: 1200×156, about 7.7:1, the same file on desktop and phone). The images carry **no text** (generators
  garble Arabic letters). *Changed again 2026-12-06 (user):* the delivered strips (2928×352, 8.3:1) came without
  words, so the site writes them: the Derja lines, the button and 18+ over the strip's empty side from the `md`
  width up, in a bar under the strip below it (a phone's strip is about 40 px tall). Shown whole, mirrored in
  Arabic so the empty side follows the text.
- Slots: the strip row on Home (between the title and the tiles); a separate 16:9 casino image behind the casino
  page's jackpot banner, with the site's text over it. Until an image exists, the slot falls back to today's look.
- Files: `frontend/src/assets/posters/{home,casino,sports,live}.webp` at 2928×352 (from the user's
  `frontend/public/{Home,Casino,Sports,LiveCasino}.jpg`, WebP quality 82, 22–40 KB); `casino-jackpot.webp` at
  1600×900 (16:9), under 250 KB, not made yet.
- No real clubs, players, kits, logos or brands; the 18+ mark stays on the site's footer and goes on each strip.

### Strip prompts (give the bulldog logo, `frontend/public/LOGOsvg.svg`, as the reference image)

Most generators stop at 21:9: pick the widest ratio offered (Midjourney: `--ar 77:10`), then crop the middle band
to 1200×156.

Shared style: *Ultra-wide panoramic web banner, very short and very wide (about 8:1), everything important inside
one thin horizontal band across the middle. Cinematic sports-and-casino art, dark near-black background (#050506),
bold brand red (#d91f26) and deep red (#7f1418) lighting with gold highlights, glossy 3D illustration style, high
contrast, dramatic rim light, a muscular friendly bulldog mascot matching the reference logo, small enough that its
head and shoulders fit inside the band, Tunisian touches (Sidi Bou Said blue-and-white doors, mosaic patterns) used
subtly. Subject on the right quarter; the left two-thirds an empty, calm dark gradient with a soft red glow, for
text added later. No text, no letters, no numbers, no logos, no real teams or brands.*

1. **home** — the bulldog in a red jersey with no badge, one paw on a football, a fan of playing cards in the
   other, a night-lit Sidi Bou Said doorway and a soft stadium glow behind.
2. **casino** — a row of golden slot reels spilling gold coins and red gems, the bulldog in a tuxedo beside them,
   coins in mid-air, red velvet and mosaic tiles.
3. **sports** — a night stadium under red floodlights seen wide, a ball flying across the band leaving a red light
   trail, the bulldog in a plain red kit mid-kick, the crowd as soft bokeh.
4. **live** — a roulette wheel spinning with motion blur seen from a low angle, red and gold chip stacks, the
   bulldog as the croupier in a waistcoat, a luxurious red-lit studio.

The site lays these over each strip's empty side (the button translated in EN/FR/AR):

| Strip | Arabic script | Arabizi | Button |
|---|---|---|---|
| home | مرحبا بيك! العب و ربّح | Mar7ba bik! El3eb w rabba7 | Join now |
| casino | الجاكبوت يستنّى فيك | El jackpot yestanna fik | Claim coins |
| sports | راهن على فريقك و عيش الماتش | Rahen 3la ferkek w 3ich el match | Bet now |
| live | الطاولة حاضرة، إيجا العب | Ettawla 7adhra, ija el3eb | Play live |

### Jackpot banner prompt (`casino-jackpot.webp`, 16:9, no text: the site writes the jackpot over it)

*Cinematic sports-and-casino poster art, dark near-black background (#050506), bold brand red (#d91f26) and deep
red (#7f1418) lighting with gold highlights, glossy 3D illustration style, high contrast, dramatic rim light, a
muscular friendly bulldog mascot matching the reference logo, Tunisian touches (Sidi Bou Said blue-and-white doors,
Mediterranean night, mosaic patterns) used subtly. No text, no letters, no numbers, no logos, no real teams or
brands. 16:9, subject on the right third, the left half calm and dark for text. A towering golden slot machine
bursting with gold coins and red gems, the bulldog in a tuxedo pulling the lever, coins raining, red velvet and
mosaic tiles.*

## 6. Ledger and reports

User decisions: the owner, super admins and admins each pick the dates (From–To) on their ledger and reports; the
reports get the same pages for all three, trend charts, per-game and per-product splits, and a comparison with the
previous period. Built last.

### Today

- The API already takes `?from&to` (Tunis days, both included) on `GET /api/office/ledger`, `ledger.csv` and every
  `/api/office/reports/*`; the screens only offer fixed periods (`ReportControls`, `shared/lib/period.ts`).
- Owner: Ledger only. Super admin: Ledger, Transfers, Gaming (+ a game detail page whose endpoint is a 404 stub,
  `reports/handlers.go`). Admin: Transfers, Games; no Ledger page, though the ledger endpoint already serves staff.
- `report_daily` is per player and Tunis day, with no product or game.

### Date range

- `ReportControls` keeps the fixed periods and adds **Custom**: two date fields, From and To, in Tunis days. To can't
  be before From or after today; the API's existing `common.validation.period` answer shows on the field. The choice
  sits in the page URL (`?from=…&to=…`), so a refresh or a shared link keeps it.
- Every ledger and report page uses it, for all three roles. The fixed period labels lose their hard-coded sample
  dates ("Last 14 days · 04–17 Oct" becomes "Last 14 days").

### Same pages for all three

- Owner gets **Gaming** and **Transfers** (whole network; one row per super admin) — new owner routes and nav
  entries reusing the super admin pages' components.
- Admin gets a **Ledger** page (the shared `OfficeLedger`, its own account's movements).

### Per-product and per-game

- **0016** (user's schema review): `report_daily_games (account_id, business_date, product, game, stakes, wins, ggr,
  rounds)`, PK `(account_id, business_date, product, game)`; `product` is `sports`, `casino`, `liveCasino` or
  `jackpot`; `game` is the game's slug, `''` for sports and jackpot. *Claude's call:* jackpot prizes get their own
  product line, so a game's numbers show only its own play and the products still add up to the day's totals. Filled by `Aggregate` in the same pass, from `ledger_txns.meta` (`product`,
  `game`), idempotent like `report_daily`. Existing days are filled on the first run (a one-off backfill over the
  whole ledger, *Claude's call*).
- Gaming report: totals split by product (three tiles: stakes, wins, profit per product) and a "By game" table
  (product, game, rounds, stakes, wins, profit). The game detail page's endpoint answers from it (no more 404):
  that game's totals, day by day, and by account below.

### Trend charts

- `GET /api/office/reports/gaming` also returns `series`: stakes, wins and profit per day (per month when the range
  is over 92 days, *Claude's call*). Above each Gaming table: a bar chart of profit with stakes and wins as lines;
  hand-drawn SVG, the site's colours, readable in both directions (Arabic), with the numbers available as a table
  for screen readers. Built with the `dataviz` skill's rules.

### Compare to previous period

- Every report total comes with `previous`: the same totals for the same number of days just before `from`. Each tile
  shows the change (▲ 12% / ▼ 4%, profit up in green). None for "All time", and "—" when the previous value is 0.

## Non-goals

- Per-player RTP control (not offered by licensed providers; breaks fair-play rules).
- Taking money back from anyone but a direct child.
- A minimum stake for the jackpot, a public list of jackpot winners, an owner setting for the 100 TND.
- Any change to sports bet cash-out.

## Anti-goals

- The jackpot's drop moment leaking through any API, log or timing.
- Demo play touching the ledger, real balances, reports, cashback, promos or the jackpot.
- A player's jackpot celebration hiding the way out: it always has a close button.

## Left to the builder

Endpoint shapes in `openapi.yaml`, query names, component split, the poll interval for the demo balance, test
layout (each piece leaves backend tests with the money paths covered, FE tests for the new screens, EN/FR/AR strings),
HANDOFF.md and spec updates.
