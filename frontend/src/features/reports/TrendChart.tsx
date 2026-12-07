import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'

type Point = { date: string; stakesMillimes: number; winsMillimes: number; ggrMillimes: number }

// Categorical slots 1–3 of the dataviz palette, dark steps, validated on the back office's surface #141417 (lightness,
// chroma, CVD ΔE 12.8, normal-vision ΔE 27.4, contrast ≥ 3:1): profit, stakes, wins in that order.
const COLORS = { profit: '#338ced', stakes: '#e76624', wins: '#00a888' } as const

const W = 720
const H = 240
const PAD = { top: 12, right: 12, bottom: 28, left: 64 }

/** The axis ticks: a round step (1, 2, 2.5 or 5 × 10ⁿ, whole TND) from below lo to above hi, so zero is one of them. */
function axis(lo: number, hi: number) {
  let mag = 1000
  while (mag * 10 <= (hi - lo) / 4) mag *= 10
  const step = [mag, 2 * mag, 2.5 * mag, 5 * mag, 10 * mag].find((s) => s % 1000 === 0 && s * 4 >= hi - lo)!
  const first = Math.floor(lo / step)
  return Array.from({ length: Math.ceil(hi / step) - first + 1 }, (_, i) => (first + i) * step)
}

/** A bar whose data end is rounded (4 px) and whose baseline end is square. */
function bar(x: number, w: number, base: number, y: number) {
  const r = Math.min(4, w / 2, Math.abs(base - y))
  if (y <= base) return `M${x},${base}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${base}Z`
  return `M${x},${base}V${y - r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y - r}V${base}Z`
}

/**
 * The gaming report's trend (spec 2026-11-28 §6): profit as bars, stakes and wins as lines, all in TND on one axis.
 * Hovering a day shows its three values; the same numbers are a table for screen readers. Time runs left to right in
 * every language.
 */
export function TrendChart({ unit, points }: { unit: 'day' | 'month'; points: Point[] }) {
  const { t, i18n } = useTranslation()
  const f = useFormat()
  const [hover, setHover] = useState<number | null>(null)
  if (!points.length) return null
  const label = (date: string) =>
    unit === 'day' ? f.dayMonth(date) : new Intl.DateTimeFormat(i18n.language, { month: 'short', year: 'numeric', timeZone: 'UTC' }).format(new Date(`${date}-01`))
  const values = points.flatMap((p) => [p.stakesMillimes, p.winsMillimes, p.ggrMillimes])
  const ticks = axis(Math.min(0, ...values), Math.max(0, ...values) || 1000)
  const lo = ticks[0]!
  const hi = ticks.at(-1)!
  const plotW = W - PAD.left - PAD.right
  const plotH = H - PAD.top - PAD.bottom
  const y = (v: number) => PAD.top + ((hi - v) / (hi - lo)) * plotH
  const band = plotW / points.length
  const mid = (i: number) => PAD.left + band * i + band / 2
  const barW = Math.max(2, Math.min(28, band * 0.6))
  const base = y(0)
  const every = Math.ceil(points.length / 6)
  const line = (key: 'stakesMillimes' | 'winsMillimes') => points.map((p, i) => `${mid(i)},${y(p[key])}`).join(' ')
  const series = [
    { key: 'profit', value: (p: Point) => p.ggrMillimes },
    { key: 'stakes', value: (p: Point) => p.stakesMillimes },
    { key: 'wins', value: (p: Point) => p.winsMillimes },
  ] as const
  const shown = hover === null ? null : points[hover]!

  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-wrap gap-x-5 gap-y-1 text-sm text-zinc-300">
        {series.map((s) => (
          <li key={s.key} className="flex items-center gap-2">
            <span aria-hidden="true" className={s.key === 'profit' ? 'size-3 rounded-[3px]' : 'h-0.5 w-4 rounded-full'} style={{ background: COLORS[s.key] }} />
            {t(`superAdmin.gaming.series.${s.key}`)}
          </li>
        ))}
      </ul>
      {/* Below 640 px the chart scrolls sideways, like the report tables, so its 11-unit labels stay about 10 px. */}
      <div className="overflow-x-auto">
        <div dir="ltr" className="relative min-w-[640px]">
          <svg viewBox={`0 0 ${W} ${H}`} className="h-auto w-full" aria-hidden="true">
            {ticks.map((v) => (
              <g key={v}>
                <line x1={PAD.left} x2={W - PAD.right} y1={y(v)} y2={y(v)} stroke="#27272a" strokeWidth={1} />
                <text x={PAD.left - 8} y={y(v)} dy="0.32em" textAnchor="end" className="fill-zinc-400 text-[11px]">
                  {f.amount(fromMillimes(v))}
                </text>
              </g>
            ))}
            <line x1={PAD.left} x2={W - PAD.right} y1={base} y2={base} stroke="#52525b" strokeWidth={1} />
            {points.map((p, i) => (
              <path key={p.date} d={bar(mid(i) - barW / 2, barW, base, y(p.ggrMillimes))} fill={COLORS.profit} opacity={hover === null || hover === i ? 1 : 0.55} />
            ))}
            <polyline points={line('stakesMillimes')} fill="none" stroke={COLORS.stakes} strokeWidth={2} strokeLinejoin="round" />
            <polyline points={line('winsMillimes')} fill="none" stroke={COLORS.wins} strokeWidth={2} strokeLinejoin="round" />
            {shown && hover !== null && (
              <g>
                <line x1={mid(hover)} x2={mid(hover)} y1={PAD.top} y2={H - PAD.bottom} stroke="#a1a1aa" strokeWidth={1} strokeDasharray="3 3" />
                {(['stakesMillimes', 'winsMillimes'] as const).map((k) => (
                  <circle key={k} cx={mid(hover)} cy={y(shown[k])} r={4} fill={k === 'stakesMillimes' ? COLORS.stakes : COLORS.wins} stroke="#141417" strokeWidth={2} />
                ))}
              </g>
            )}
            {points.map((p, i) =>
              // Counted from the last day: today always has its label, evenly spaced from the others.
              (points.length - 1 - i) % every === 0 ? (
                <text key={p.date} x={mid(i)} y={H - 8} textAnchor="middle" className="fill-zinc-400 text-[11px]">
                  {label(p.date)}
                </text>
              ) : null,
            )}
            {/* Hover targets: the whole column of each day, wider than its marks. */}
            {points.map((p, i) => (
              <rect key={p.date} x={PAD.left + band * i} y={PAD.top} width={band} height={plotH} fill="transparent" onPointerEnter={() => setHover(i)} onPointerLeave={() => setHover(null)} />
            ))}
          </svg>
          {shown && hover !== null && (
            <div
              className="pointer-events-none absolute top-2 z-10 flex -translate-x-1/2 flex-col gap-0.5 rounded-xl border border-zinc-700 bg-ink px-3 py-2 text-13 tabular-nums shadow-lg"
              style={{ left: `${(mid(hover) / W) * 100}%` }}
            >
              <span className="font-bold">{label(shown.date)}</span>
              {series.map((s) => (
                <span key={s.key} className="flex items-center gap-2 text-zinc-300">
                  <span aria-hidden="true" className="size-2 rounded-full" style={{ background: COLORS[s.key] }} />
                  {t(`superAdmin.gaming.series.${s.key}`)} <span className="ms-auto font-bold text-white">{f.money(fromMillimes(s.value(shown)))}</span>
                </span>
              ))}
            </div>
          )}
        </div>
      </div>
      <table className="sr-only">
        <thead>
          <tr>
            <th scope="col">{t('superAdmin.gaming.gameCols.date')}</th>
            {series.map((s) => (
              <th key={s.key} scope="col">
                {t(`superAdmin.gaming.series.${s.key}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {points.map((p) => (
            <tr key={p.date}>
              <th scope="row">{label(p.date)}</th>
              {series.map((s) => (
                <td key={s.key}>{f.money(fromMillimes(s.value(p)))}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
