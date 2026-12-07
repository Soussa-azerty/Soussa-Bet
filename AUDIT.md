# Apple-design audit — [BRAND] frontend

Session 3, 2026-10-21. Done with the `apple-design` skill (Apple's WWDC design talks — *Designing Fluid Interfaces*, *The Details of UI Typography*, the eight design principles — translated for the web). Scope: the whole frontend at 390px and 1440px, EN/FR/AR, player side, sign-in/sign-up and back office.

**Status:** every finding is done, as the user picked: session 5 (2026-10-21) fixed 1, 2, 3, 6, 8 and 11, session 6 (2026-10-22) fixed 4, 5, 7, 9 and 10, and session 7 (2026-10-22) did the leftovers of 2, 4 and 5 (each finding's "Session 7" line). Each has a "Done" line saying what was actually built, and what wasn't (details in HANDOFF.md). Each finding has the principle it breaks, the evidence, a fix and a rough effort (S = under an hour, M = a few hours, L = a day or more, or needs a design decision). Ask the user which ones to do.

Evidence comes from the code (`grep` counts) and from measurements in Chrome DevTools at 390×844 (player pages signed out, back office signed in as each role).

## Priority 1 — the phone experience feels unresponsive

### 1. Nothing reacts when you tap (Response)
- **Principle:** feedback starts on press, not on release. A control that doesn't change when your finger lands on it feels dead.
- **Evidence:** there are 0 `active:` (press) styles in `src/`, against 52 `hover:` styles. Tailwind v4 only applies `hover:` on devices that can hover, so on phones buttons, odds, chips, dock tabs, game tiles and list rows show no feedback at all until the next page or state appears.
- **Fix:** add a press state to the shared pieces — `buttonClass`, `OddsButton`, `ChipGroup`/`Segmented` pills, `Dock` items, `GameCard`, `ListRow`/account rows — e.g. `active:scale-[0.97] active:brightness-90` with `transition-transform duration-100`. Put the scale behind `motion-safe:` so reduced-motion users get only the colour change.
- **Effort:** S–M (mostly shared components).
- **Done (session 5):** `press` in `shared/ui/styles.ts` plus an `active:` colour on buttons, odds, chips, segmented controls, quick picks, game tiles and Home tiles; colour only on list rows and sidebar links; dock tabs dim. The scale sits behind `motion-safe:`. Static `ListRow`s aren't tappable, so they got nothing.

### 2. Tap targets below 44px
- **Principle:** 44×44pt minimum touch target (Apple HIG; the project's own UI kit says "Touch ≥ 44 px"). Flexibility and accessibility.
- **Evidence (390px, all 25 player and sign-up routes):** 78 filter chips are 40px tall (`ChipGroup h-10`); 85 footer links are 23px tall; the "‹ Account" / "‹ Wallet" back links are 20px tall; sign-up step 3's "Edit" link is 25×20px; the phone brand link is 41px tall.
- **Fix:** chips to `h-11` (or keep the 40px look and grow the hit area with padding or an `::after` inset); footer links `py-2.5` with `inline-flex min-h-11`; back links and "Edit" `min-h-11 inline-flex items-center`.
- **Effort:** S.
- **Done (session 5):** chips keep the 40px look with a 44px `::after` hit area; footer links, back links, "Edit" and the phone brand link are 44px, with negative margins so nothing moved. Not done: `Segmented` options (40px inside a 48px track) and `CheckChip` (owner settings, desktop).
- **Session 7:** `Segmented` options and `CheckChip` got the same 44px `::after` hit area (measured: 44px and 44.4px), and the cash-out code page's own two buttons got `press` plus an `active:` colour.

### 3. No feedback while a page loads (Response)
- **Principle:** every input gets an immediate response; never leave the user wondering whether a tap registered.
- **Evidence:** every route is lazy-loaded (`page()` in `src/app/router.tsx`), and there's no `useNavigation()`, no `isPending` styling and no progress indicator anywhere (0 hits). On a slow phone connection, tapping a dock tab or a game tile does nothing visible until the chunk arrives.
- **Fix:** a thin progress bar at the top of `PlayerLayout`, `BackOfficeLayout` and `AuthLayout` when `useNavigation().state === 'loading'`, and a pending style on `NavLink`/`Dock` items (`isPending` from the `className` callback) so the tapped tab lights up at once. Optionally preload route chunks on `pointerdown`/hover.
- **Effort:** S.
- **Done (session 5):** one bar for all three shells, in `src/app/RouteProgress.tsx` (the root route's element), with a 150ms delay; `isPending` lights dock tabs, the desktop nav and back-office sidebar links. No preloading.

### 4. Phones can pick odds but have nowhere to place them (Purpose, wayfinding)
- **Principle:** every screen should answer "what can I do and how do I finish?". Purpose: don't offer an action without its outcome.
- **Evidence:** odds buttons are tappable on phones (they turn red), but the bet slip is hidden below 1024px because the brief (§07) doesn't design a phone slip. A phone user can select picks and then has no way to see them, set a stake or place the bet.
- **Fix (needs a design decision):** a bottom sheet above the dock. Collapsed, it shows the pick count and potential return; dragged or tapped, it expands to the full slip. Build it the Apple way: 1:1 drag tracking with Pointer Events, release velocity handed to a spring (drawer/sheet values: damping ≈ 0.8, response ≈ 0.3 s), the snap point chosen from the projected landing point (`current + (v/1000)·0.998/(1−0.998)`), rubber-banding past the top, interruptible mid-flight. That needs a small gesture hook or a spring library (none is installed).
- **Effort:** L (design + build).
- **Done (session 6):** there was no design, so this is a smaller version of the fix above, to confirm with the user: `PhoneBetSlip` (`features/betting/`), a bar above the dock with the pick count and potential return that opens the full `BetSlip` in a bottom-sheet `<dialog>`, on Sports, In-Play and Virtuals. Dragging the grabber row tracks the finger 1:1 and gives a quarter of an upward pull; on release the sheet closes if its projected landing (offset + velocity × 0.998 / 0.002) passes half its height, and otherwise springs back. No spring library: the CSS transition with an iOS sheet curve stands in for the spring. Not done: one detent only (no half-height stop), and only the grabber row drags, not the whole sheet.
- **Session 7:** the user kept the design. A half-height stop (sheets taller than 60% of the screen) and a whole-sheet drag, through `useDrag` (`shared/lib/useDrag.ts`); release goes to the stop nearest the projected landing. The whole sheet drags only when the slip fits without scrolling; a slip that scrolls keeps native scrolling and drags by its grabber row.

## Priority 2 — motion and materials

### 5. The drawer and panels appear and vanish instantly (spatial consistency, behaviour)
- **Principle:** things should enter from where they come from and leave the same way, and gesture-driven motion should be interruptible springs, not snaps.
- **Evidence:** the back-office `<dialog>` drawer and its backdrop pop in and out with no motion (no transition on `dialog` or `::backdrop`); `<details>` panels (game "How to play", safer gambling tools, bet selections, promotion key terms) snap open. Only the chevrons rotate (`transition-transform`).
- **Fix:** slide the drawer in from its edge and out the same way (`translate-x` from −100%, mirrored in RTL), fade the backdrop with it — CSS `@starting-style` plus `transition-behavior: allow-discrete` animates `<dialog>` open and close without a library. Add swipe-to-close: 1:1 tracking, then commit or cancel on release velocity *sign*, not position. Height-animate panels with `interpolate-size: allow-keywords` where supported. Reduced motion: opacity only.
- **Effort:** M (S without swipe-to-close).
- **Done (session 6):** `.dialog-motion` in `index.css` (`@starting-style`, `transition-behavior: allow-discrete`, `overlay`): the drawer slides in from its start edge and out the same way (mirrored in Arabic) while the backdrop fades; the same class slides the bet slip sheet up and pops the confirmations. `<details>` panels ease their height with `interpolate-size` (Chromium) and fade elsewhere. Not done: swipe-to-close on the drawer (not picked); Promotions' "Key terms" is a checkbox, not `<details>`, and still snaps.
- **Session 7:** swipe-to-close on the drawer (1:1, mirrored in Arabic, closes if the projected landing passes half its width; it uses the same projection as the sheet rather than the velocity sign suggested above), and "Key terms" eases its height through a 0fr → 1fr grid row (every browser), fading only under reduced motion.

### 6. Opaque bars with hard dividers (materials and depth)
- **Principle:** navigation chrome is a floating functional layer; translucency keeps context visible under it and conveys hierarchy. Use scroll-edge effects where content meets chrome, not 1px rules.
- **Evidence:** the dock, the phone top bars (player, game, sign-up, back office) and the sticky back-office bar are solid `bg-ink` with a `border-surface-2` line. Content scrolls under the dock and simply disappears; no surface uses `backdrop-filter` (0 hits).
- **Fix:** `bg-ink/80 backdrop-blur-xl backdrop-saturate-150` on the dock and the sticky bars, a short gradient or blur edge instead of the border, and a solid fallback under `prefers-reduced-transparency: reduce` and `prefers-contrast: more`. Keep text on these bars at its current weight or heavier.
- **Effort:** S.
- **Done (session 5):** `.bar-glass` (`index.css`) with the solid fallback, on the dock and the back-office sticky bar — the only bars content scrolls under (the player, game and sign-up top bars don't stick). Hairline borders kept.

### 7. Reduced motion is only handled for one spinner
- **Principle:** reduced motion means a gentler equivalent, not no feedback.
- **Evidence:** the only `motion-reduce:` in `src/` is the game window's spinner. Today there's little motion (chevron rotations, colour transitions), so the risk is small. But findings 1, 4 and 5 add motion, and each must ship with its reduced-motion version (opacity cross-fades, no scale or slide, no overshoot).
- **Effort:** S, alongside 1/4/5.
- **Done (session 6):** the motion from 4, 5 and 10 drops to a fade under `prefers-reduced-motion` (finding 1's shrink already did); the sheet still follows a drag, since that motion is the user's own. Not seen in a browser: the DevTools tools used here can't emulate reduced motion.

### 8. iPhone safe areas are ignored
- **Principle:** craft and flexibility — adapt to the device's shape.
- **Evidence:** 0 uses of `env(safe-area-inset-*)`, and the viewport meta has no `viewport-fit=cover`. The fixed dock (`bottom-0`, 70px) can sit under the home indicator, especially when added to the home screen or in landscape.
- **Fix:** `viewport-fit=cover` in `index.html`; `padding-bottom: env(safe-area-inset-bottom)` on `Dock`, with the shells' bottom padding `calc(70px + env(safe-area-inset-bottom))`; side insets on the bars in landscape.
- **Effort:** S.
- **Done (session 5):** as suggested, plus side padding on `body`, the drawer and sign-up's pinned buttons. Not yet seen on a real iPhone.

## Priority 3 — typography and craft

### 9. Text sizes are fixed pixels, with no type scale (typography, flexibility)
- **Principle:** respect the reader's text-size setting (Dynamic Type) and build hierarchy from a deliberate scale — "nothing is random".
- **Evidence:** 346 text sizes are arbitrary pixel values (`text-[15px]` 100×, `text-[13px]` 93×, `text-[17px]` 26×, … 31 distinct sizes) against 275 rem-based Tailwind sizes. A user who raises the browser's default font size only gets bigger text in about half the places, and 31 sizes is more than any design needs.
- **Fix:** define a type scale as `@theme` tokens in rem (e.g. 11 · 13 · 15 · 17 · 22 · 28 · 34 · 44 · 56 · 80) and replace the arbitrary values screen by screen; keep the display face's tight leading for large sizes.
- **Effort:** M (mechanical, touches many files — do it in one pass with a codemod-style search and replace, then re-run the overflow sweep in the handoff).
- **Done (session 6):** 31 rem tokens in `@theme` (`--text-10` … `--text-112`, named by their px size at 16px), and all 346 `text-[Npx]` replaced by `text-N`. Like the old classes they set only `font-size`, so nothing moves at the default text size; the 390px overflow sweep (all player and sign-up routes, EN and AR) is clean. Not done: folding the 31 sizes into a shorter scale. Each matches a design, so snapping them would move screens already compared with the designs; that's the user's call.

### 10. Irreversible actions are a single tap (agency, forgiveness)
- **Principle:** confirm only what's destructive and can't be undone — and then always confirm.
- **Evidence:** "Start 24-hour break" and self-exclusion (Safer gambling), and cancelling a cash-out code, are one-tap buttons. The pages are static today, so nothing happens yet.
- **Fix:** when these are wired to the API, add a confirmation that states the consequence ("You won't be able to bet until 21 Oct, 18:40"). Don't add confirmations to reversible actions (opt in, favourites, filters).
- **Effort:** S, at wiring time.
- **Done (session 6):** `Confirm` (`shared/ui/Confirm.tsx`): "Start 24-hour break", "Exclude me" and "Cancel code" each open an alert that states the consequence, with the safe choice focused. Confirming only closes it until the pages are wired to the API. Cancelling a code says nothing about cashback, which is still an open decision. Reversible actions got nothing.

### 11. A 252 KB mascot image on most pages (craft)
- **Evidence:** `src/shared/assets/mascot.png` is 251,845 bytes and appears on Home, Sports, Casino, Live casino, Promotions, Game, Log in and sign-up. `logo.png` is 27,813 bytes.
- **Fix:** ship WebP/AVIF versions (typically 80–90% smaller) with `<picture>`, and give the images explicit `width`/`height` to avoid layout shift.
- **Effort:** S.
- **Done (session 5):** `mascot.webp`, 29 KB (−88%), replaces the PNG everywhere through `Mascot` (`shared/ui/Logo.tsx`), which sets width/height. WebP alone, no `<picture>`/AVIF, since every target browser reads WebP. `logo.png` (28 KB) left as it is.

## Already right — keep it

- **Focus:** a visible `:focus-visible` ring everywhere.
- **Right-to-left:** layouts mirror correctly (logical properties, `ltr()` for numbers and codes, directional icons flip).
- **Numbers:** odds and money use tabular figures.
- **Controls:** native radios and checkboxes underneath the styling — familiar and accessible.
- **Drawer:** the back-office drawer gets a focus trap, Esc, a backdrop and focus return from `<dialog>` + `showModal()`.
- **Wayfinding:** "‹ Account" back links, the close ✕ on sign-in and sign-up, the dock's active tab and the account section nav.
- **Colour:** red is kept for actions, live status and selection.
- **Restraint:** no gratuitous animation. Star fields were static at audit time; in session 7 the user asked for them to move, so each star now drifts slowly around its place (random amplitude, periods and start points) and stays still under reduced motion.
