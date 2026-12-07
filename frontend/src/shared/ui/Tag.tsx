import type { ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'

const tones = {
  sent: 'bg-brand-tint text-brand-light',
  danger: 'border border-danger-line bg-danger-tint text-brand-light',
  light: 'bg-zinc-100 text-ground',
  outline: 'border border-zinc-700',
  muted: 'border border-zinc-400',
  dashed: 'border border-dashed border-zinc-400',
  brand: 'bg-brand text-white',
  success: 'bg-success-tint text-green-400',
  dark: 'bg-line text-zinc-300',
  black: 'bg-ground text-white',
}
export type TagTone = keyof typeof tones

/** Coloured label for a movement type or status. `small` is the uppercase badge ("SUPER ADMIN", "ACTIVE"). */
export function Tag({ tone, small = false, children, className }: { tone: TagTone; small?: boolean; children: ReactNode; className?: string }) {
  return (
    <span
      className={cn(
        'inline-block whitespace-nowrap',
        small ? 'rounded-[5px] px-1.5 py-0.5 text-10 font-extrabold uppercase tracking-[1px]' : 'rounded-md px-2 py-[3px] text-13 font-bold',
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  )
}

const dots = {
  on: 'bg-green-500',
  live: 'bg-brand',
  off: 'border-2 border-zinc-400',
}

/** Status dot: on = active, live = in play now, off = paused or not started. */
export function StatusDot({ tone }: { tone: keyof typeof dots }) {
  return <span aria-hidden="true" className={cn('inline-block size-2 shrink-0 rounded-full', dots[tone])} />
}
