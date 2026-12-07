import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useTopGames } from '@/features/casino/api'
import { GameCard } from '@/features/casino/GameCard'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { Icon } from '@/shared/ui/Icon'

const arrow = 'flex size-11 items-center justify-center rounded-xl border border-zinc-800 bg-surface hover:bg-surface-2 active:bg-surface-2'

/**
 * The casino lobby's most-played row (spec 2026-11-28 §4): the games people played most for real money in the last
 * 30 days, each with its biggest win. A swipeable row that snaps to each card; arrows on desktop. None until anything
 * is played.
 */
export function MostPlayed() {
  const { t } = useTranslation()
  const f = useFormat()
  const list = useRef<HTMLUListElement>(null)
  const games = useTopGames().data?.items ?? []
  if (!games.length) return null
  // Toward the row's end (left in Arabic); smooth unless the reader asked for reduced motion.
  const scroll = (towardEnd: boolean) => {
    const el = list.current
    if (!el) return
    const rtl = getComputedStyle(el).direction === 'rtl' ? -1 : 1
    const still = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    el.scrollBy({ left: (towardEnd ? 1 : -1) * rtl * el.clientWidth * 0.8, behavior: still ? 'auto' : 'smooth' })
  }

  return (
    <section aria-labelledby="most-played" className="flex flex-col gap-4">
      <div className="flex items-center justify-between gap-3">
        <h2 id="most-played" className="font-display text-32 font-black uppercase leading-none md:text-40">
          {t('player.casino.mostPlayed')}
        </h2>
        <div className="flex gap-2 max-md:hidden">
          <button type="button" aria-label={t('player.casino.scrollBack')} onClick={() => scroll(false)} className={arrow}>
            <Icon name="chevronLeft" />
          </button>
          <button type="button" aria-label={t('player.casino.scrollNext')} onClick={() => scroll(true)} className={arrow}>
            <Icon name="chevronRight" />
          </button>
        </div>
      </div>
      <ul ref={list} className="-mx-4 flex snap-x snap-mandatory scroll-px-4 gap-2.5 overflow-x-auto px-4 pb-1 sm:-mx-6 sm:scroll-px-6 sm:gap-4 sm:px-6">
        {games.map((game) => (
          <li key={game.slug} className="flex w-[148px] shrink-0 snap-start flex-col gap-1.5 sm:w-[188px]">
            <GameCard game={game} />
            <span className="text-13 font-bold tabular-nums text-amber-300">
              {t('player.casino.biggestWin', { amount: f.money(fromMillimes(game.biggestWinMillimes), { cents: true }) })}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}
