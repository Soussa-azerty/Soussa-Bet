import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import type { useJackpot } from './api'
import { useCountUp } from './useCountUp'

type Win = NonNullable<ReturnType<typeof useJackpot>['data']>['wins'][number]
type Tier = 'minor' | 'major'

/**
 * The weekly jackpot's Minor and Major cards in the casino flyer (spec 2026-12-05 § B). The front counts up to what
 * the tier pays now, or says it was won and for how much; a press turns it over to who won it and when ("Amira B."),
 * or says it's still to win. Reduced motion swaps the faces without turning. Nothing shows without a week or a winner.
 */
export function JackpotCards({ minor, major, wins, className }: { minor: number; major: number; wins: Win[]; className?: string }) {
  if (!minor && !major && !wins.length) return null
  return (
    <div className={cn('grid grid-cols-2 gap-2.5', className)}>
      <Card tier="minor" amount={minor} win={wins.find((w) => w.tier === 'minor')} />
      <Card tier="major" amount={major} win={wins.find((w) => w.tier === 'major')} />
    </div>
  )
}

function Card({ tier, amount, win }: { tier: Tier; amount: number; win?: Win }) {
  const { t } = useTranslation()
  const f = useFormat()
  const [flipped, setFlipped] = useState(false)
  const shown = useCountUp(amount)
  const face = 'flex min-w-0 flex-col gap-1 rounded-2xl border p-3 text-start [backface-visibility:hidden] [grid-area:1/1] md:p-4'
  const tierName = (
    <span className="text-11 font-extrabold uppercase tracking-[1.6px] text-amber-300 md:text-13">{t(`player.jackpotWin.${tier}`)}</span>
  )
  let front = t('player.casino.jackpotSoon')
  if (amount > 0) front = f.money(fromMillimes(shown), { cents: true })
  else if (win) front = t('player.casino.jackpotCard.won', { amount: f.money(fromMillimes(win.paidMillimes), { cents: true }) })
  return (
    <button
      type="button"
      aria-pressed={flipped}
      onClick={() => setFlipped(!flipped)}
      className="h-full rounded-2xl [perspective:900px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
    >
      {/* Both faces fill the card, so the two cards stay one height whichever face shows. */}
      <span className={cn('grid h-full [transform-style:preserve-3d] motion-safe:transition-transform motion-safe:duration-500', flipped && '[transform:rotateY(180deg)]')}>
        <span aria-hidden={flipped || undefined} className={cn(face, 'border-amber-300/40 bg-surface/90 hover:border-amber-300/70')}>
          {tierName}
          <span className={cn('font-extrabold tabular-nums', amount > 0 ? 'text-lg md:text-2xl' : 'text-15 md:text-xl')}>{front}</span>
          <span className="text-xs text-zinc-400">{t('player.casino.jackpotCard.flip')}</span>
        </span>
        <span aria-hidden={!flipped || undefined} className={cn(face, 'border-zinc-700 bg-ground/95 [transform:rotateY(180deg)]')}>
          {tierName}
          {win ? (
            <>
              <span className="text-15 font-extrabold md:text-17">
                {/* bdi: a Latin name keeps its full stop at its end inside Arabic, an Arabic one inside English. */}
                <Trans i18nKey="player.casino.jackpotCard.wonBy" values={{ name: win.name }} components={{ name: <bdi /> }} />
              </span>
              <span className="text-xs text-zinc-400">{f.dateTime(win.wonAt)}</span>
            </>
          ) : (
            <span className="text-sm text-zinc-200">{t('player.casino.jackpotCard.notWon')}</span>
          )}
        </span>
      </span>
    </button>
  )
}
