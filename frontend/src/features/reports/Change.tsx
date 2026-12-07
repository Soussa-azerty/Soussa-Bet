import { useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { cn } from '@/shared/lib/cn'

/**
 * A report total's change against the previous period (spec 2026-11-28 §6): "▲ 12% vs previous period", green when the
 * change is good (`upIsGood`), red when bad, with the direction in words for screen readers; "—" when the previous
 * value was 0; nothing without a previous period (all time) or while it loads. `plain` drops the colour, for tiles
 * whose own colour it would fight.
 */
export function Change({ now, before, upIsGood = true, plain = false }: { now: number; before: number | undefined; upIsGood?: boolean; plain?: boolean }) {
  const { t } = useTranslation()
  const f = useFormat()
  if (before === undefined) return null
  const vs = <span className="font-normal opacity-80">{t('backOffice.change.vs')}</span>
  if (before === 0) {
    return (
      <span className="text-13 font-bold">
        — {vs}
      </span>
    )
  }
  const pct = ((now - before) / Math.abs(before)) * 100
  const dir = pct > 0.5 ? 'up' : pct < -0.5 ? 'down' : null
  const good = dir !== null && (dir === 'up') === upIsGood
  return (
    <span className="text-13 font-bold tabular-nums">
      <span className={cn(!plain && dir && (good ? 'text-green-400' : 'text-brand-light'))}>
        {dir && (
          <>
            <span aria-hidden="true">{dir === 'up' ? '▲' : '▼'} </span>
            <span className="sr-only">{t(`backOffice.change.${dir}`)} </span>
          </>
        )}
        {f.percent(Math.abs(pct), 0)}
      </span>{' '}
      {vs}
    </span>
  )
}
