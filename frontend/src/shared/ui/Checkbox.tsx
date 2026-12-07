import type { ComponentProps, ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'

/** `compact` is the 14px back-office size; the default is the sign-in size. */
export function Checkbox({ label, compact = false, className, ...input }: Omit<ComponentProps<'input'>, 'type'> & { label: ReactNode; compact?: boolean }) {
  return (
    <label className={cn('inline-flex min-h-11 cursor-pointer items-center gap-3 text-zinc-300', compact ? 'text-sm' : 'text-base', className)}>
      <input type="checkbox" className={cn('shrink-0 cursor-pointer accent-brand', compact ? 'size-5' : 'size-6')} {...input} />
      {label}
    </label>
  )
}
