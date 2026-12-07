import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import { useStreamEvent, useStreamTopics } from '@/shared/api/useStream'
import { Button } from '@/shared/ui/Button'
import { Icon } from '@/shared/ui/Icon'
import { Mascot } from '@/shared/ui/Logo'

type Win = { tier: 'minor' | 'major'; amountMillimes: number; unpaidMillimes: number }

/** A live `notification` that is a jackpot win, or null (other notifications share the event). */
function jackpotOf(data: unknown): Win | null {
  const d = (data ?? {}) as { type?: unknown; tier?: unknown; amountMillimes?: unknown; unpaidMillimes?: unknown }
  const amount = d.amountMillimes
  // What the monthly maximum winnings kept back (spec 2026-12-05 § C), 0 when nothing.
  const unpaid = typeof d.unpaidMillimes === 'number' && Number.isSafeInteger(d.unpaidMillimes) && d.unpaidMillimes > 0 ? d.unpaidMillimes : 0
  return d.type === 'jackpot' && (d.tier === 'minor' || d.tier === 'major') && typeof amount === 'number' && Number.isSafeInteger(amount) && amount > 0
    ? { tier: d.tier, amountMillimes: amount, unpaidMillimes: unpaid }
    : null
}

const COINS = 24
const COUNT_MS = 1600
const still = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

/**
 * The jackpot celebration (spec 2026-11-28 §3), anywhere on the player site: a modal dialog, so it sits in the top layer
 * above a game, in full screen too. Coins burst out, the tier shows and the amount counts up beside the mascot; "Keep
 * playing" closes it and the game keeps running behind, as do the close button and Escape. Reduced motion: a fade,
 * no coins, the amount at once.
 */
export function JackpotWin({ player }: { player: boolean }) {
  const { t } = useTranslation()
  const f = useFormat()
  const queryClient = useQueryClient()
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [win, setWin] = useState<Win | null>(null)
  const [shown, setShown] = useState(0)
  useStreamTopics(player ? ['notifications'] : [])
  useStreamEvent('notification', (data) => {
    void queryClient.invalidateQueries({ queryKey: ['me', 'notifications'] })
    const won = jackpotOf(data)
    if (!won) return
    setShown(still() ? won.amountMillimes : 0)
    setWin(won)
  })

  useEffect(() => {
    if (!win) return
    if (dialog.current && !dialog.current.open) dialog.current.showModal()
    if (still()) return
    let start = -1 // the first frame's time: frames and performance.now() needn't share a clock
    let frame = 0
    const tick = (now: number) => {
      if (start < 0) start = now
      const p = Math.min(1, Math.max(0, (now - start) / COUNT_MS))
      setShown(Math.round(win.amountMillimes * (1 - (1 - p) ** 3))) // ease-out: fast at first, settling on the amount
      if (p < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [win])

  const close = () => dialog.current?.close()
  return (
    <dialog
      ref={dialog}
      aria-labelledby={titleId}
      onClose={() => setWin(null)}
      className="dialog-motion dialog-pop fixed inset-0 z-40 m-auto h-fit w-[min(440px,calc(100%-32px))] max-w-none rounded-[26px] border border-amber-300/40 bg-surface p-0 text-zinc-100 backdrop:bg-black/80"
    >
      {win && (
        <div className="relative flex flex-col items-center gap-2.5 overflow-hidden px-6 pb-6 pt-10 text-center">
          <span aria-hidden="true" className="pointer-events-none absolute inset-0">
            {Array.from({ length: COINS }, (_, i) => (
              <span key={i} className="jackpot-coin" style={{ '--angle': `${(360 / COINS) * i}deg`, '--delay': `${(i % 6) * 45}ms` } as CSSProperties} />
            ))}
          </span>
          <button
            type="button"
            aria-label={t('player.jackpotWin.close')}
            onClick={close}
            className="absolute end-3 top-3 flex size-11 items-center justify-center rounded-xl text-zinc-300 hover:bg-surface-2 active:bg-surface-2"
          >
            <Icon name="x" />
          </button>
          <Mascot className="relative h-28 w-auto" />
          <p className="relative text-13 font-extrabold uppercase tracking-[1.6px] text-amber-300">
            {t('player.jackpotWin.tier', { tier: t(`player.jackpotWin.${win.tier}`) })}
          </p>
          <h2 id={titleId} className="relative font-display text-50 font-black uppercase leading-none">
            {t('player.jackpotWin.title')}
          </h2>
          {/* The count is for the eyes; screen readers get the amount once. */}
          <p aria-hidden="true" className="relative font-display text-44 font-black tabular-nums text-amber-300">
            {f.money(fromMillimes(shown), { cents: true })}
          </p>
          <p className="sr-only">{f.money(fromMillimes(win.amountMillimes), { cents: true })}</p>
          {win.unpaidMillimes > 0 && (
            <p className="relative text-15 font-bold text-amber-300">
              {t('player.wallet.overMonthlyMax', { amount: f.money(fromMillimes(win.unpaidMillimes), { cents: true }) })}
            </p>
          )}
          <p className="relative text-15 text-zinc-300">{t('player.jackpotWin.paid')}</p>
          <Button size="lg" onClick={close} autoFocus className="relative mt-2 w-full">
            {t('player.jackpotWin.keepPlaying')}
          </Button>
        </div>
      )}
    </dialog>
  )
}
