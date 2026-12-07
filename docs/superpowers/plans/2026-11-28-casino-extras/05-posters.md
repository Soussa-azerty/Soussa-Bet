# Piece 5 — Poster slots with Derja text — Implementation Plan

> Executed inline (superpowers:executing-plans, no subagents), 2026-11-29. Ledger `.superpowers/sdd/05-posters/progress.md`.

**Goal (spec 2026-11-28 §5):** the user's AI images, with no text in them, shown on the site with the Derja lines laid
over them as real text (Arabic script and Arabizi) and a button; a slot without its image keeps today's look.

## Decisions (builder)

- Images: `frontend/src/assets/posters/{home,casino,sports,live}.webp` (1600×900, < 250 KB), found at build time by
  `import.meta.glob` in `src/shared/posters.ts` (`posterUrl(name)`); nothing to configure, none needed to build.
- Home: a swipeable, snapping row between the title and the tiles, one slide per image present; the join poster
  (`/signup`) only once the session says signed out. Casino: the casino image replaces the banner's drawn circle and
  mascot. Phones crop to the subject (`object-position` 75 %); Arabic mirrors the image so its calm side follows the
  text. Each poster carries 18+.
- The Derja lines are the poster's words, the same in every site language (`lang="aeb"` / `"aeb-Latn"`); the buttons
  are translated (`player.posters.*`, EN/FR/AR).

## Tasks

- 5.1 `posters.test.tsx` (images mocked: home, sports, casino present, live absent): slides, both scripts, button,
  18+, no join poster for a player, the casino banner's image → `shared/posters.ts`, `routes/player/Posters.tsx`,
  HomePage, CasinoPage, strings.
