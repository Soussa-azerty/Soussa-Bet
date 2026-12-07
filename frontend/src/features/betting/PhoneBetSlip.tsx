import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { cn } from '@/shared/lib/cn'
import { useDrag } from '@/shared/lib/useDrag'
import { Icon } from '@/shared/ui/Icon'
import { BetSlip } from './BetSlip'
import { useBetSlip } from './slip'

/**
 * The bet slip on phones (below lg), where the side column is hidden: a bar above the dock with the pick count and
 * potential return, which opens the full slip in a bottom sheet. Place it last on the page, so it sits under the content
 * at the end and sticks above the dock while scrolling. The sheet opens at full height and closes with ✕, Esc, the
 * backdrop or a drag down; a tall sheet also stops halfway down the screen, like an iOS sheet's medium height.
 */
export function PhoneBetSlip() {
  const { t } = useTranslation()
  const f = useFormat()
  const sheet = useRef<HTMLDialogElement>(null)
  // How far the sheet sits below full height: 0, or lowered to the half-height stop.
  const rest = useRef(0)
  // Dragging the whole sheet needs touch-action: none, which also stops it scrolling, so only when nothing scrolls.
  const [fits, setFits] = useState(true)
  const slip = useBetSlip()

  // Eases to a stop on the sheet's transition; clearing the offset lets a closing sheet slide out from where it is.
  const settle = (y: number) => {
    rest.current = y
    if (!sheet.current) return
    sheet.current.style.transition = ''
    sheet.current.style.translate = y ? `0 ${y}px` : ''
  }
  const open = () => {
    const dialog = sheet.current
    if (!dialog) return
    dialog.showModal()
    setFits(dialog.scrollHeight <= dialog.clientHeight)
  }
  const close = () => {
    settle(0)
    sheet.current?.close()
  }

  // The sheet follows the finger 1:1 and resists being pulled above full height. On release it goes to the stop nearest
  // where the flick would carry it: full height, halfway down the screen (sheets taller than 60% of it), or closed.
  const drag = useDrag(
    'y',
    (offset) => {
      if (!sheet.current) return
      const y = rest.current + offset
      sheet.current.style.transition = 'none'
      sheet.current.style.translate = `0 ${y > 0 ? y : y / 4}px`
    },
    (landing) => {
      const height = sheet.current?.offsetHeight ?? 0
      const stops = height > window.innerHeight * 0.6 ? [0, height - window.innerHeight / 2, height] : [0, height]
      const y = rest.current + landing
      const stop = stops.reduce((best, s) => (Math.abs(s - y) < Math.abs(best - y) ? s : best))
      if (stop === height) close()
      else settle(stop)
    },
  )

  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        onClick={open}
        className="bar-glass sticky bottom-[calc(70px+env(safe-area-inset-bottom))] z-10 flex min-h-[60px] w-full items-center gap-2.5 border-t border-surface-2 px-4 py-2 text-start transition-colors active:bg-surface-2 lg:hidden"
      >
        <span className="font-display text-22 font-black uppercase leading-none">{t('player.bet.slip')}</span>
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-brand text-xs font-extrabold">{slip.selections.length}</span>
        <span className="ms-auto flex flex-col items-end">
          <span className="text-xs text-zinc-400">{t('player.bet.potentialReturn')}</span>
          <span className="font-extrabold tabular-nums">{f.money(slip.totals.potentialReturn, { cents: true })}</span>
        </span>
        <Icon name="chevronUp" size={20} className="shrink-0 text-zinc-400" />
      </button>

      <dialog
        ref={sheet}
        aria-label={t('player.bet.slip')}
        // Esc closes it without close(): clear the offset here too.
        onCancel={() => settle(0)}
        // A click on the dialog itself (not its content) is a click on the backdrop.
        onClick={(event) => event.target === event.currentTarget && close()}
        className="dialog-motion dialog-from-bottom fixed inset-x-0 bottom-0 top-auto z-30 m-0 max-h-[calc(100dvh-env(safe-area-inset-top)-16px)] w-full max-w-none overflow-y-auto overscroll-contain rounded-t-[26px] border-t border-zinc-800 bg-ground p-0 text-zinc-100 backdrop:bg-black/70 lg:hidden"
      >
        <div
          {...drag}
          className={cn(
            'flex flex-col pb-[calc(12px+env(safe-area-inset-bottom))] pl-[calc(12px+env(safe-area-inset-left))] pr-[calc(12px+env(safe-area-inset-right))]',
            fits ? 'touch-none' : 'touch-pan-y',
          )}
        >
          {/* The grabber row drags even when the content scrolls. */}
          <div className="relative flex h-11 shrink-0 touch-none items-center justify-center">
            <span aria-hidden="true" className="h-[5px] w-10 rounded-full bg-zinc-600" />
            <button
              type="button"
              aria-label={t('player.bet.closeSlip')}
              onClick={close}
              className="absolute end-0 top-0 flex size-11 items-center justify-center rounded-xl text-zinc-300 hover:bg-surface-2 active:bg-surface-2"
            >
              <Icon name="x" size={22} />
            </button>
          </div>
          <BetSlip />
        </div>
      </dialog>
    </>
  )
}
