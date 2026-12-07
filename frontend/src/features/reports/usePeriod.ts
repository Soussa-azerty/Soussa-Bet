import { useSearchParams } from 'react-router'
import { periodRange, tunisDay } from '@/shared/lib/period'

/** The fixed periods a report offers ("custom" is the From–To choice). */
export type FixedPeriod = 'last14' | 'today' | 'thisMonth' | 'allTime'
export type Range = { from?: string; to?: string }

const fixed: FixedPeriod[] = ['last14', 'today', 'thisMonth', 'allTime']
const DAY = 86_400_000
const isDay = (v: string | null): v is string => !!v && /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(v))
const shift = (day: string, days: number) => new Date(Date.parse(day) + days * DAY).toISOString().slice(0, 10)

/** Today in Tunisia, the latest day a report can end. */
export const today = () => tunisDay(new Date().toISOString())

/** The same number of days just before `range` (the tiles' previous period); none without a start (all time). */
export function previousRange({ from, to }: Range): Range | null {
  if (!from || !to) return null
  const days = Math.round((Date.parse(to) - Date.parse(from)) / DAY) + 1
  return { from: shift(from, -days), to: shift(from, -1) }
}

/**
 * A report page's period, kept in its URL so a refresh or a shared link keeps it: `?period=thisMonth`, or
 * `?from=2026-10-01&to=2026-10-12` for custom dates (Tunis days, both included). Every caller on the page reads the same.
 */
export function useReportPeriod(fallback: FixedPeriod = 'last14') {
  const [params, setParams] = useSearchParams()
  const from = params.get('from')
  const to = params.get('to')
  const custom = isDay(from) && isDay(to) && from <= to ? { from, to } : null
  const named = fixed.find((p) => p === params.get('period'))
  const period: FixedPeriod | 'custom' = custom ? 'custom' : (named ?? fallback)
  const range: Range = custom ?? periodRange(period === 'custom' ? fallback : period)
  const update = (set: (next: URLSearchParams) => void) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        for (const key of ['period', 'from', 'to']) next.delete(key)
        set(next)
        return next
      },
      { replace: true },
    )
  return {
    period,
    range,
    previous: previousRange(range),
    setPeriod: (p: FixedPeriod) => update((next) => next.set('period', p)),
    setCustom: (r: { from: string; to: string }) =>
      update((next) => {
        next.set('from', r.from)
        next.set('to', r.to)
      }),
  }
}
