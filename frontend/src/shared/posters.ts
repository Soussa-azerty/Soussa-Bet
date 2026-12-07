// The posters' images (spec 2026-11-28 §5), made by the user from the spec's prompts, in src/assets/posters/:
// {home,casino,sports,live}.webp are Home's 2928×352 banner strips (no text: the site writes it), casino-jackpot.webp
// the 16:9 image behind the casino page's jackpot banner. The build picks up whichever exist; a slot without one keeps
// its look.
const files = import.meta.glob<string>('../assets/posters/*.webp', { eager: true, import: 'default' })

export type PosterName = 'home' | 'casino' | 'sports' | 'live' | 'casino-jackpot'

/** The poster's image URL, or undefined while the user hasn't added it. */
export const posterUrl = (name: PosterName): string | undefined => files[`../assets/posters/${name}.webp`]
