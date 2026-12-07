import type { CSSProperties } from 'react'
import { cn } from '@/shared/lib/cn'

// Placeholder artwork in the brand palette until providers send real game tiles.
const arts = {
  stripes: { background: 'repeating-linear-gradient(-55deg, #d91f26 0 10px, #c21a21 10px 20px)', color: '#fff' },
  split: { background: 'linear-gradient(150deg, #d91f26 0 34%, #1f1f23 34% 100%)', color: '#fff' },
  dots: { background: 'radial-gradient(#3f3f46 1.3px, transparent 1.6px) 0 0 / 9px 9px, #0b0b0d', color: '#fff' },
  bars: { background: 'repeating-linear-gradient(0deg, #3f3f46 0 6px, #27272a 6px 12px)', color: '#fff' },
  ring: { background: '#f4f4f5', color: '#0b0b0d' },
  dark: { background: 'linear-gradient(160deg, #27272a, #0b0b0d)', color: '#fff' },
} satisfies Record<string, CSSProperties>

export type Art = keyof typeof arts

/** A game tile: patterned background with the title in the display font, bottom-start. */
export function GameArt({ art, title, className, titleClassName }: { art: Art; title?: string; className?: string; titleClassName?: string }) {
  return (
    <div aria-hidden={title ? undefined : true} className={cn('relative overflow-hidden', className)} style={arts[art]}>
      {art === 'ring' && <span className="absolute -end-[22%] -top-[22%] aspect-square w-[60%] rounded-full border-[11px] border-brand" />}
      {title && (
        <span className={cn('absolute bottom-1.5 start-2 whitespace-pre-line font-display font-black uppercase leading-[0.95]', titleClassName)}>{title}</span>
      )}
    </div>
  )
}
