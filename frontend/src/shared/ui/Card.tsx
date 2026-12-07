import type { ComponentProps, ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'
import { eyebrow } from './styles'

/** The dark rounded panel every section sits in. */
export function Card({ className, ...props }: ComponentProps<'section'>) {
  return <section className={cn('rounded-[18px] border border-zinc-800 bg-surface', className)} {...props} />
}

/** Card with a small uppercase title and divided rows ("Recent additions", "Recently sent"). */
export function ListCard({ title, footer, children, className }: { title: string; footer?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <Card className={cn('overflow-hidden', className)}>
      <h2 className={cn(eyebrow, 'px-[18px] pb-2 pt-4')}>{title}</h2>
      <ul className="tabular-nums">{children}</ul>
      {footer && <div className="border-t border-line px-[18px] pb-4 pt-3 text-sm font-bold">{footer}</div>}
    </Card>
  )
}

export function ListRow({ title, meta, value, className }: { title: ReactNode; meta?: ReactNode; value: ReactNode; className?: string }) {
  return (
    <li className={cn('flex items-center justify-between gap-2.5 border-t border-line px-[18px] py-3', className)}>
      <span className="flex min-w-0 flex-col">
        <span className="text-15 font-bold">{title}</span>
        {meta && <span className="text-xs text-zinc-400">{meta}</span>}
      </span>
      <span className="shrink-0 text-15 font-extrabold">{value}</span>
    </li>
  )
}

/** Numbered block of a long form ("1 · The shop"); `grid` lays fields out in responsive columns, the legend in the first cell once there are three. */
export function FormSection({ legend, grid = false, children }: { legend: ReactNode; grid?: boolean; children: ReactNode }) {
  return (
    <Card className="p-5">
      <fieldset className={grid ? '@container grid grid-cols-[repeat(auto-fit,minmax(min(230px,100%),1fr))] gap-4' : 'flex flex-col gap-3'}>
        {/* Floated, a legend is an ordinary grid cell instead of the fieldset's caption; 722px holds three 230px columns and their gaps
            (Create admin gets 747px at 1440 once Windows draws a page scrollbar). */}
        <legend className={cn(eyebrow, grid ? 'col-span-full float-start @min-[722px]:col-span-1' : 'mb-3.5 w-full')}>{legend}</legend>
        {children}
      </fieldset>
    </Card>
  )
}

/** Card heading row: title on the start side, optional link or note on the end side. `id` is what the card's aria-labelledby points at. */
export function CardHeader({ id, title, children, className }: { id: string; title: string; children?: ReactNode; className?: string }) {
  return (
    <div className={cn('flex flex-wrap items-center justify-between gap-2 px-5 py-4', className)}>
      <h2 id={id} className="text-lg font-extrabold">
        {title}
      </h2>
      {children}
    </div>
  )
}
