import type { ReactNode } from 'react'
import logo from '@/shared/assets/logo.svg'
import { BRAND } from '@/shared/config'
import { cn } from '@/shared/lib/cn'

/** The bulldog, drawn from the same vector as the header logo: crisp at any size, already cached. Size it with a height class; width/height give its shape before it loads, so nothing jumps. */
export function Mascot({ className }: { className?: string }) {
  return <img src={logo} alt="" width={812} height={878} className={className} />
}

/** Bulldog mark + brand name. `compact` is the back-office sidebar size; `badge` sits under the name. */
export function Logo({ compact = false, badge }: { compact?: boolean; badge?: ReactNode }) {
  return (
    <span className="flex items-center gap-2.5 text-white">
      <img src={logo} alt="" className={cn('object-contain', compact ? 'h-11 w-10' : 'h-[50px] w-[46px]')} />
      <span className="flex flex-col items-start gap-1">
        <span className={cn('font-display font-black leading-[0.9] tracking-[1px]', compact ? 'text-26' : 'text-4xl')}>{BRAND}</span>
        {badge}
      </span>
    </span>
  )
}
