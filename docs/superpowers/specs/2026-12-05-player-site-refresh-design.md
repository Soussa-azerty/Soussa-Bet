# Player site refresh — design (2026-12-05)

The user's list of 2026-12-05 split into three pieces, built in this order:

- **A — layout and wording** (frontend only): this document, approved 2026-12-05.
- **B — Minor/Major flip cards with growing amounts**: its own section below once approved.
- **C — 100,000 TND monthly maximum winnings, enforced**: its own section below once approved.

## A — layout and wording

**Why.** On a laptop the player site sits in a 1100–1440 px column with empty sides, the header looks plain, a few
buttons say the wrong thing, and "Join & claim" / "Join to play" always open sign-up, even for a signed-in player
(a bug the user hit).

**Goals.**

1. Desktop header: links centred; sticky with a blurred background; each link with an icon and an underline on the
   active page (In-play's dot pulses); where one row doesn't fit, the links take a centred second row.
2. Full width: every player page fills the screen (Home, Sports, In-play, Casino, Live casino, Promotions, My bets,
   Game, Deposit, Withdraw, Cash-out code and the account pages), with wider side margins on large screens. The
   user chose forms full width too.
3. "Stay in control" leaves the side column on Sports and My bets and becomes a full-width strip at the page's end.
4. Casino flyer: "Play jackpot games" becomes "Claim coins" and goes to Promotions; the home poster's casino button
   (hidden until poster images exist) gets the same label and link.
5. "Join & claim" becomes "Claim". Signed out → sign-up; signed in → Deposit (`/wallet`; the welcome offer pays on
   the first deposit). Live casino flyer: signed out "Join to play" → sign-up; signed in "Play now" → the tables.
6. Live casino flyer: new text and style (red glow, the wheel turns slowly unless reduced motion is asked for).
7. Live casino "Latest results" removed, with its sample data and strings.
8. Footer: the logo, and "Maximum winnings: 100,000 TND per month across all products" (EN/FR/AR; the amount
   formatted per language). Enforcing it is piece C.

**Non-goals.** Poster images; the phone Dock; sign-in pages (their centred cards stay); jackpot cards (B); the cap's
enforcement (C).

**Anti-goals.** A signed-in player sent to sign-up; text lines so long they're hard to read on a 1920 px screen
(full width is for grids and columns, paragraphs keep their measure); motion that ignores reduced motion.

**Approaches.**

- *Edit each page's container classes and the existing components* (chosen): the pages each have their own grid, so
  dropping `mx-auto max-w-[…]` per page is the smallest change; reuse `Logo`, `buttonClass`, `useSession`, `Icon`.
- *A shared page-container component*: one place for the width, but every page's grid differs, so it adds a layer
  for a one-class change. Rejected.
- *Redesign the phone navigation too*: not asked; the Dock and phone bar stay. Rejected.

**Calls made by Claude (the user can correct them).** Claim → Deposit when signed in; header icons reuse `Icon`
names already in the set; the footer line's wording above; long paragraphs keep a max width inside full-width pages.

**Left to the builder.** Exact spacing, the icons per link, the live casino flyer's words in FR/AR, test updates.

## B — Minor/Major flip cards, growing amounts

**Why.** The weekly jackpot shows one big fixed number. The user wants it to feel alive: each prize grows as players
stake, a player can see whether it dropped and who won it.

**What the user decided (2026-12-05).** Only Minor and Major (no third jackpot, no daily jackpots); two cards in the
casino flyer, the flyer's art and mascot kept; each card flips 180° on tap/click to show the winner as first name +
initial ("Amira B.") with when they won, or that it hasn't dropped yet; the amount = a starting amount + a share of
stakes ("seed + share"); the owner alone sets it, as today.

**Goals.**

1. Owner's Jackpot page: besides the week's total and the Minor share, a **stake share** (0–10 %, two decimals; the
   form suggests 1 %). Each tier gets the stake share × its own share (Minor 25 % of 1 % = 0.25 % of every stake).
2. A tier's amount now = its starting amount + its stake share × the real-money casino stakes (the stakes the claim
   already counts: settled or open rounds, not cancelled, demo never) placed from its week's start until the first of:
   now, its win, its week's end. A won tier stops growing; a tier unwon at its week's end keeps the amount it reached
   and stays due (as today).
3. The claim (unchanged: hidden random moment, first real-money stake at or after it, SKIP LOCKED, house pays) pays the
   amount reached **including the winning stake**, stores it as the drop's paid amount, and the win dialog and the
   notification show that amount.
4. `GET /api/casino/jackpot` (anyone) adds, per tier, this running week's win if any: `{tier, name, wonAt,
   paidMillimes}`. `name` is "First L." made on the server; the full name never leaves it. `minorMillimes` /
   `majorMillimes` become the live amounts still to win (starting amounts + growth).
5. Casino flyer: the big number = Minor + Major still to win; the "Minor · …" line goes (its card shows it); two cards,
   **Minor** and **Major**, each with its live amount (refreshed every 15 s, counting up to the new value).
   - Front: tier, amount (still to win, or "Won · amount paid" once won).
   - Back (after the flip): "Amira B." + day and time, or "Not won yet this week — it can drop on any real-money stake."
   - The card is a button (`aria-pressed`); only the visible face is read by screen readers; reduced motion swaps
     the faces without turning.
6. The owner's page lists, per tier, the amount now (running week) or the amount paid (won).

**Non-goals.** More tiers; daily jackpots; super admins setting jackpots; per-network jackpots; a jackpot wallet that
money moves into (the house still pays only at the win).

**Anti-goals.** A visitor learning a winner's full name or public ID; the drop moment leaking through the growing
amount (it doesn't: growth depends on stakes, not on the moment); the lobby's polling slowing the stake path.

**Approaches.**

- *Compute the growth when asked* (chosen): sum the week's stakes from `game_rounds` (indexed on `created_at`) when
  the pool is read and when a tier is claimed. No write on the stake path; the pool answer is cached per instance for
  10 s so lobby polling costs one sum per 10 s.
- *A running counter updated by every stake*: always ready, but every real-money stake would update the same two rows
  — a hot row on the busiest path. Rejected.
- *Move each stake's share into a jackpot wallet*: real money moves on every stake, ledger noise, and the owner's
  reports change. Rejected; the house pays at the win as today.

**Backend.** Migration 0018: `jackpot_drops` gets `stake_share_ppm int NOT NULL DEFAULT 0 CHECK (0..100000)` (parts per
million, so a split never rounds a share away) and `paid bigint` (millimes, set with the win; `CHECK (paid IS NULL OR
won_at IS NOT NULL)`), app may update `paid`. Weeks saved before 0018 keep share 0 and grow by nothing. `POST
/api/office/jackpot` takes `stakeShareBP` (0–1000). openapi + generated zod updated. The user reviews 0018 before it's
applied, as with every migration.

**Left to the builder.** The count-up animation, the cards' look inside the flyer on phones (stacked under the text),
the 10 s cache's shape, test names.

## C — 100,000 TND monthly maximum winnings, enforced

**Why.** The house's exposure per player is capped: the footer says it (piece A) and the site must apply it.

**What the user decided (2026-12-05).** The cap counts **gross payouts**; past it the win is **capped, then real-money
play pauses** until the 1st.

**Goals.**

1. Each player's **payouts this month** (Tunis calendar month): sports bet returns (won and half-won legs as paid,
   cash-outs), real-money casino and live casino win credits (their cash and bonus parts), jackpot prizes. Not
   payouts: refunds (voids, rollbacks, cancelled rounds), cashback, bonus conversions, transfers, deposits. A
   resettlement that takes a win back lowers the month it was paid in.
2. **Cap: 100,000.000 TND** (100,000,000 millimes) per player per month, one constant in the backend and the
   frontend's footer. *shortcut: not an owner setting; make it one if the owner wants to change it.*
3. **Sports placement**: a bet whose possible return passes what's left this month is refused (409
   `MAX_WINNINGS`, details `leftMillimes`); the slip says how much can still be won this month.
4. **Sports settlement**: a win credits at most what's left; the rest isn't paid and the bet shows "Over monthly
   maximum: X". A later resettlement works from what was actually paid. **Cash-out**: refused when its amount passes
   what's left (same code), never cut.
5. **Casino** (and live casino): a win credit pays at most what's left; the round keeps the part not paid and game
   history shows it. The aggregator still gets a success answer (the round is settled on our side).
6. **Jackpot**: a prize pays at most what's left; the drop's `paid` is what was paid.
7. **Pause**: once a player's payouts reach the cap, real-money bets, real-money game launches and real-money casino
   debits are refused (409 `MONTHLY_MAX_REACHED`) until the 1st, 00:00 Tunis. Demo play stays open. The player sees
   why (bet slip, game page) and when it ends.
8. The player's Wallet page shows "Won this month: X of 100,000 TND".

**Non-goals.** An owner setting for the amount; flags in the owner's reports; capping withdrawals.

**Anti-goals.** A payout ever crossing the cap through a race (two wins at once): the check and the update happen in
the payout's transaction on the player's own row; paying a player less than their bet returns *without telling them*.

**Approaches.**

- *A per-player monthly counter* (chosen): table `monthly_payouts (player_id, month date, paid bigint, PRIMARY KEY
  (player_id, month))`, updated in the same transaction as each payout (row lock = no race); every check is one row.
- *Sum the ledger each time*: no new table, but a sum over the month's entries on every bet placement and casino
  debit — the hot paths. Rejected.
- *Cap at withdrawal*: simpler, but the user chose capping the win and pausing play. Rejected.

**Backend.** Migration 0019: `monthly_payouts` as above; `game_rounds.unpaid bigint NOT NULL DEFAULT 0` (the part of a
win not paid); bets keep their paid amount and the unpaid part (the builder finds the right columns in 0012). New
problem codes in openapi + EN/FR/AR messages. The user reviews 0019 before it's applied.

**Left to the builder.** Where each payout path calls the shared "pay at most what's left" helper (one helper in a
small package both `casino/wallet` and `sports/settlement` use), the Tunis-month boundary helper (reuse the Tunis-day
code), the exact UI wording.
