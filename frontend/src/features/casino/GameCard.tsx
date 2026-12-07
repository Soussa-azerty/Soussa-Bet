import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { cn } from '@/shared/lib/cn'
import { GameArt } from '@/shared/ui/GameArt'
import { Icon } from '@/shared/ui/Icon'
import { press } from '@/shared/ui/styles'
import { Tag, type TagTone } from '@/shared/ui/Tag'
import { artFor, kindKey, type Game } from './api'
import { useFavourites, useFavouriteToggle } from './favourites'


const badgeTone: Record<NonNullable<Game['badge']>, TagTone> = { hot: 'brand', new: 'black', jackpot: 'light' }

/** Portrait casino tile with badge, favourite heart (a CSS-only checkbox) and the name under it. */
export function GameCard({ game }: { game: Game }) {
  const { t } = useTranslation()
  const art = artFor(game.slug)
  return (
    <div className="relative flex min-w-0 flex-col gap-2">
      <Link to={`/games/${game.slug}`} aria-label={game.title} className={cn('relative block overflow-hidden rounded-[14px] border border-zinc-800 active:brightness-90', press)}>
        <GameArt art={art} className="aspect-[3/4]" />
        <span
          className={cn(
            'absolute inset-x-3 bottom-2.5 font-display text-22 font-black uppercase leading-[0.9] sm:text-30',
            art === 'ring' ? 'text-ground' : 'text-white',
          )}
        >
          {game.title}
        </span>
      </Link>
      {game.badge && (
        <Tag tone={badgeTone[game.badge]} small className="absolute start-2.5 top-2.5">
          {t(`player.casino.badges.${game.badge}`)}
        </Tag>
      )}
      <FavouriteToggle game={game} className="absolute end-2 top-2" />
      <span className="flex flex-col">
        <span className="truncate text-15 font-bold">{game.title}</span>
        <span className="truncate text-13 text-zinc-400 max-sm:hidden">{t(`player.casino.kinds.${kindKey(game)}`, { provider: game.provider })}</span>
      </span>
    </div>
  )
}

/** Heart that turns red when the game is a favourite. */
export function FavouriteToggle({ game, square = false, className }: { game: Pick<Game, 'slug' | 'title'>; square?: boolean; className?: string }) {
  const { t } = useTranslation()
  const liked = useFavourites().has(game.slug)
  const toggleFavourite = useFavouriteToggle()
  return (
    <label className={cn('cursor-pointer', className)}>
      <input
        type="checkbox"
        checked={liked}
        onChange={() => toggleFavourite(game.slug)}
        aria-label={t('player.casino.favourite', { game: game.title })}
        className="peer sr-only"
      />
      <span
        className={cn(
          'flex items-center justify-center text-white peer-checked:text-[#ff3b42] peer-checked:[&>svg]:fill-current',
          'peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand-light',
          square ? 'size-[50px] rounded-xl border border-zinc-800 bg-surface hover:bg-surface-2' : 'size-10 rounded-full bg-ink/60',
        )}
      >
        <Icon name="heart" size={18} />
      </span>
    </label>
  )
}

/** Light "Daily cashback" panel beside the casino and live casino heroes. */
export function CashbackCard({ title, body, cta, to, className }: { title: string; body: string; cta: string; to: string; className?: string }) {
  const { t } = useTranslation()
  return (
    <div className={cn('flex flex-[1_1_300px] flex-col gap-3.5 rounded-[22px] bg-zinc-100 px-6 py-7 text-ground sm:px-7', className)}>
      <span className="text-13 font-extrabold uppercase tracking-[2px] text-brand-deep">{t('player.casino.dailyCashback')}</span>
      <h2 className="font-display text-44 font-black uppercase leading-[0.9] lg:text-50">{title}</h2>
      <p className="text-15 text-zinc-700">{body}</p>
      <Link to={to} className="mt-auto inline-flex h-12 items-center self-start rounded-xl bg-ground px-[22px] font-extrabold text-white hover:bg-zinc-800">
        {cta}
      </Link>
    </div>
  )
}

/** Red dot with a halo and an uppercase label ("LIVE", "38 TABLES LIVE NOW") on dark glass. */
export function LivePill({ children }: { children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full bg-ink/80 px-2.5 py-1 text-xs font-extrabold uppercase tracking-[1px] text-white">
      <span aria-hidden="true" className="size-[9px] shrink-0 rounded-full bg-brand shadow-[0_0_0_3px_rgba(217,31,38,0.3)]" />
      {children}
    </span>
  )
}

const tableArt = {
  roulette: 'bg-ground text-white',
  cards: 'bg-[radial-gradient(120%_90%_at_50%_0%,#2a2a30_0_55%,#141417_55%_100%)] text-white',
  wheel: 'bg-zinc-100 text-ground',
  stripes: 'bg-[repeating-linear-gradient(-55deg,#d91f26_0_16px,#c21a21_16px_32px)] text-white',
  dots: 'bg-ground bg-[radial-gradient(#3f3f46_1.4px,transparent_1.4px)] bg-[length:14px_14px] text-white',
}
export type TableArt = keyof typeof tableArt

/** Landscape live-table picture: patterned background, LIVE, name bottom-start. */
export function TableArtwork({ art, title }: { art: TableArt; title: string }) {
  const { t } = useTranslation()
  return (
    // Phones show these two to a row (half width), so the artwork, title and pills shrink below sm.
    <span className={cn('relative block aspect-[7/5] overflow-hidden sm:aspect-[16/10]', tableArt[art])}>
      {art === 'roulette' && (
        <span
          aria-hidden="true"
          className="absolute -end-6 top-3 size-[92px] rounded-full border-4 border-zinc-100 bg-[repeating-conic-gradient(#d91f26_0_9.73deg,#050506_9.73deg_19.46deg)] sm:-end-8 sm:top-5 sm:size-[150px] sm:border-[6px]"
        />
      )}
      {art === 'wheel' && (
        <span
          aria-hidden="true"
          className="absolute -end-8 -top-8 size-[112px] rounded-full border-[5px] border-ground bg-[repeating-conic-gradient(#d91f26_0_22.5deg,#0b0b0d_22.5deg_45deg)] sm:-end-12 sm:-top-12 sm:size-[190px] sm:border-8"
        />
      )}
      {art === 'cards' && (
        <>
          <span
            aria-hidden="true"
            className="absolute start-[calc(50%-24px)] top-4 h-14 w-10 -rotate-[8deg] rounded-md border-2 border-zinc-100 bg-brand sm:start-[calc(50%-58px)] sm:top-[26px] sm:h-[88px] sm:w-16 sm:rounded-lg sm:border-[3px]"
          />
          <span
            aria-hidden="true"
            className="absolute start-[calc(50%+6px)] top-3.5 h-14 w-10 rotate-[10deg] rounded-md bg-zinc-100 sm:start-[calc(50%-10px)] sm:top-[22px] sm:h-[88px] sm:w-16 sm:rounded-lg"
          />
        </>
      )}
      <span className="absolute start-2.5 top-2.5 sm:start-3 sm:top-3">
        <LivePill>{t('player.bet.live')}</LivePill>
      </span>
      <span className="absolute bottom-2.5 start-3 max-w-[70%] font-display text-22 font-black uppercase leading-[0.88] sm:bottom-3 sm:start-3.5 sm:max-w-[65%] sm:text-32">{title}</span>
    </span>
  )
}
