import type { ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'

const tileTones = {
  red: { box: 'bg-brand text-white', label: '', caption: '' },
  dark: { box: 'border border-zinc-800 bg-surface', label: 'text-zinc-300', caption: 'text-zinc-400' },
  light: { box: 'bg-zinc-100 text-ground', label: '', caption: 'text-zinc-700' },
}

/** Big-number KPI tile at the top of overview and report pages. */
export function StatTile({
  tone = 'dark',
  label,
  value,
  caption,
  change,
}: {
  tone?: keyof typeof tileTones
  label: string
  value: string
  caption?: string
  /** The change against the previous period (reports' `Change`). */
  change?: ReactNode
}) {
  const look = tileTones[tone]
  return (
    <div className={cn('flex flex-col gap-1.5 rounded-2xl px-[18px] pb-5 pt-[18px]', look.box)}>
      <span className={cn('text-xs font-extrabold uppercase tracking-[1.5px]', look.label)}>{label}</span>
      <span className="font-display text-40 font-black leading-none tabular-nums">{value}</span>
      {caption && <span className={cn('text-13', look.caption)}>{caption}</span>}
      {change}
    </div>
  )
}

/** Small balance read-out in a page header ("Owner reserve 480,000 TND"). */
export function BalanceTile({ label, value, light = false }: { label: string; value: string; light?: boolean }) {
  return (
    <div className={cn('flex flex-col items-end rounded-xl px-3.5 py-2', light ? 'bg-zinc-100 text-ground' : 'border border-zinc-800 bg-surface')}>
      <span className={cn('text-11 font-extrabold uppercase tracking-[1.4px]', light ? 'text-zinc-700' : 'text-zinc-400')}>{label}</span>
      <span className="text-lg font-extrabold tabular-nums">{value}</span>
    </div>
  )
}
