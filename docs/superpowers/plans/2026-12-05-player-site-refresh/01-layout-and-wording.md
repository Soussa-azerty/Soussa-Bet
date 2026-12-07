# Piece A — layout and wording Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The player site's header, widths, buttons, live casino flyer and footer as the user asked on 2026-12-05.

**Architecture:** Frontend only (React 19, react-router, Tailwind 4, i18next EN/FR/AR). Edit each page's container
classes and existing components; no new layer. Pieces B (jackpot flip cards) and C (monthly cap) get plans 02 and 03.

**Tech Stack:** React, TypeScript, Tailwind, Vitest + Testing Library + MSW (`renderOffice(publicId, path)`).

**Spec:** `docs/superpowers/specs/2026-12-05-player-site-refresh-design.md` § A

## Global Constraints

- Every string in EN, FR and AR (`frontend/src/i18n/{en,fr,ar}/*.ts`, same keys).
- Signed out → `/signup`; signed in (role player) → `/wallet` for "Claim". Never sign-up for a signed-in player.
- Motion only under `motion-safe:`; logical properties (`ms-`, `start-`) so Arabic mirrors.
- Paragraphs keep a reading width (`max-w-[…ch]` or the existing `max-w-[46%]`) inside full-width pages.
- Don't commit: the user commits. Never run `npx prettier`.
- Gate: `npm run typecheck`, `npm run lint`, `npx vitest run`, `npm run build` in `frontend/`.

## Review Focus

- A signed-in player on Sports, Promotions or Live casino: no link in the page goes to `/signup` (Task 1 test).
- The session still loading (`undefined`): show the signed-out label but don't flash a wrong link for a player — use
  the `session === undefined` pattern already in `PlayerLayout` (render the signed-out link only once `session === null`).
- 1366 px and 1920 px wide, signed in, Arabic: header links centred, nothing overlaps (Task 7 browser check).
- The sticky header must not cover the sticky bet slip column (Sports, In-play): the asides' `top` moves below it.
- Reduced motion: the wheel and the In-play dot stand still.

---

### Task 1: "Claim" and the signed-in links (the bug)

**Files:**
- Modify: `frontend/src/routes/player/SportsPage.tsx:109-112`, `PromotionsPage.tsx:123-126`, `LiveCasinoPage.tsx:162-164`, `CasinoPage.tsx:133-138`, `Posters.tsx:12`
- Modify: `frontend/src/i18n/{en,fr,ar}/player.ts` — `sports.joinClaim` → `sports.claim` ("Claim" / "Profiter" / "احصل عليه"); `casino.playJackpot` and `posters.casino` → "Claim coins" / "Récupérer les pièces" / "اجمع العملات"; new `liveCasino.playNow` ("Play now" / "Jouer" / "العب الآن")
- Create: `frontend/src/routes/player/claim.test.tsx`

**Interfaces:** Produces `claimTo(session)`-style logic inline per page: `session?.role === 'player' ? '/wallet' : '/signup'` (pages already call `useSession()` or can).

- [ ] **Step 1: Write the failing tests** in `claim.test.tsx`:
  - `'Claim sends a visitor to sign-up'`: `renderOffice('', '/sports')` → `findByRole('link', { name: 'Claim' })` has `href="/signup"`; same on `/promotions` (the welcome card's link).
  - `'Claim sends a signed-in player to deposit'`: `renderOffice('PL-1002', '/sports')`, wait for `/1,250\.000/` (balance) → link "Claim" `href="/wallet"`; `/promotions` the same; `queryAllByRole('link').filter(a => a.getAttribute('href') === '/signup')` is empty on `/sports`, `/promotions`, `/live-casino`.
  - `'the live casino flyer: Join to play for a visitor, Play now for a player'`: visitor → link "Join to play" `/signup`; player → link "Play now" `href="#live-now"`.
  - `'the casino flyer claims coins on Promotions'`: `renderOffice('', '/casino')` → link "Claim coins" `href="/promotions"`; no "Play jackpot games".
- [ ] **Step 2:** `npx vitest run src/routes/player/claim.test.tsx` → FAIL (labels/hrefs).
- [ ] **Step 3:** Implement: the three Claim/Join links pick `to` from the session; the live flyer's signed-in link is `<a href="#live-now">`; the casino flyer's link → `/promotions`, label `player.casino.playJackpot`'s new text; poster `casino` `to: '/promotions'`. Rename the key everywhere (`grep -rn joinClaim src`).
- [ ] **Step 4:** Same test file → PASS; `npx vitest run src/routes/player` → PASS (fix `posters.test.tsx` only if it asserted the old casino label).

### Task 2: Live casino flyer and no "Latest results"

**Files:**
- Modify: `frontend/src/routes/player/LiveCasinoPage.tsx` (flyer lines 149-167; delete `results` 48-55, `finished` 129-134, the results `Card` 232-277 and unused imports)
- Modify: `frontend/src/i18n/{en,fr,ar}/player.ts` — `liveCasino.heroTitle`/`heroBody` new copy; delete `latestResults`, `everyRound`, `cols`
- Test: `frontend/src/routes/player/claim.test.tsx` (same file, live casino block)

New copy (EN / FR / AR):
- heroTitle: "Your seat is waiting" / "Votre place vous attend" / "مكانك على الطاولة في انتظارك"
- heroBody: "Real dealers deal roulette, blackjack, baccarat and game shows live, day and night. Bets from {{amount}}." /
  "De vrais croupiers en direct, jour et nuit : roulette, blackjack, baccara et jeux télévisés. Mises dès {{amount}}." /
  "موزّعون حقيقيون مباشرة ليلًا ونهارًا: روليت وبلاك جاك وباكارا وبرامج ألعاب. الرهانات من {{amount}}."

- [ ] **Step 1: Failing test** `'live casino has no latest results'`: `renderOffice('', '/live-casino')` → `findByRole('heading', { name: 'Your seat is waiting' })`; `queryByRole('table')` null; `queryByText('Latest results')` null.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Restyle the flyer: a red radial glow behind the wheel (`bg-[radial-gradient(circle_at_80%_40%,rgb(217_31_38/0.45),transparent_60%)]`), the wheel `motion-safe:animate-[spin_40s_linear_infinite]`, mascot kept, CTA row = primary (Task 1's link) + outline "See all tables" (`#live-now`, reuse `player.casino.allLiveTables`). Remove the results card and its strings.
- [ ] **Step 4:** Run → PASS.

### Task 3: Footer logo and the monthly maximum line

**Files:**
- Modify: `frontend/src/layouts/PlayerLayout.tsx:184-206`
- Modify: `frontend/src/i18n/{en,fr,ar}/player.ts` — `shell.maxWinnings`: "Maximum winnings: {{amount}} per month across all products." / "Gains maximum : {{amount}} par mois, tous produits confondus." / "الحد الأقصى للأرباح: {{amount}} شهريًا لجميع المنتجات."
- Test: `claim.test.tsx`

- [ ] **Step 1: Failing test** `'the footer shows the logo and the monthly maximum'`: `renderOffice('', '/')` → `contentinfo` contains text matching `/Maximum winnings: 100,000(\.000)? TND per month/` and a link to `/` (the logo).
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Footer: `<Link to="/"><Logo /></Link>` first, then the existing row; the line uses `f.money(100000)`.
- [ ] **Step 4:** Run → PASS.

### Task 4: Header — centred, sticky, icons

**Files:**
- Modify: `frontend/src/layouts/PlayerLayout.tsx:21-27` (add `icon` per item: sports `ball`, inPlay `live`, casino `dice`, liveCasino `cards`, promotions `gift`), `:78-142`
- Modify: `frontend/src/routes/player/SportsPage.tsx:158`, `InPlayPage.tsx:136` (aside `lg:top-[140px] min-[1800px]:top-[88px]`)

- [ ] **Step 1:** Header `sticky top-0 z-40 bg-ink/85 backdrop-blur-md`. At `min-[1800px]` a 3-column grid `grid-cols-[1fr_auto_1fr]` (logo start, nav centre, actions end); below it, logo and actions on row 1 and the nav as a centred full-width row 2 (`order-last w-full justify-center`). Links: icon + label, active underline `border-brand`, hover underline `border-zinc-600`; In-play dot `motion-safe:animate-pulse`.
- [ ] **Step 2:** `npx vitest run src/app src/routes/player` → PASS (nav links keep their names).

### Task 5: Full width

**Files:** drop `mx-auto` + `max-w-[…]` from the page roots, add `2xl:px-10`:
`routes/player/{CashOutCodePage,CasinoPage,DepositPage,GamePage,HomePage,InPlayPage,InfoPage,LiveCasinoPage,MyBetsPage,PromotionsPage(65,92),SportsPage,WithdrawPage}.tsx`, `layouts/AccountLayout.tsx:30`.

- [ ] **Step 1:** Edit the roots; keep paragraph widths. Home's tile grid stays 4 columns (`lg:grid-cols-4`); its tiles grow, fine.
- [ ] **Step 2:** `npx vitest run` → PASS.

### Task 6: "Stay in control" at the bottom

**Files:**
- Create: `frontend/src/routes/player/StayInControl.tsx` — `export function StayInControl()`: full-width strip (18+ badge, `player.sports.inControl`, `inControlBody`, link `saferTools` → `/account/safer-gambling`)
- Modify: `SportsPage.tsx:160-171` (remove from the aside; render after the grid), `MyBetsPage.tsx:284-295` (same; `lg:col-span-2` at the grid's end); delete `player.myBets.breakOrLimit` (EN/FR/AR)
- Test: `claim.test.tsx`

- [ ] **Step 1: Failing test** `'Stay in control sits at the page bottom, outside the side column'`: on `/sports` and `/my-bets` (as `PL-1002`), `findByRole('region', { name: 'Stay in control' })` and `.closest('aside')` is null.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → PASS.

### Task 7: Gate and browser check

- [ ] `npm run typecheck && npm run lint && npx vitest run && npm run build` → all green.
- [ ] Browser (Docker stack on :8000 or `npm run dev` with mocks): 1366, 1920 and 390 px, EN and AR, signed out and as a player — header centred and sticky, pages full width, Claim links right, live casino flyer, footer.
- [ ] HANDOFF.md history: one line for piece A.
