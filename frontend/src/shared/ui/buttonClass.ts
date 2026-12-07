import { cn } from '@/shared/lib/cn'
import { press } from './styles'

const variants = {
  primary: 'bg-brand text-white hover:bg-brand-deep active:bg-brand-deep',
  secondary: 'bg-zinc-100 text-ground hover:bg-white active:bg-zinc-300',
  outline: 'border border-zinc-700 text-white hover:bg-surface-2 active:bg-surface-2',
}

// Pick a size instead of overriding height or text through className: two Tailwind classes for one property don't merge.
// Heights are minimums, so a long label (French, Arabic) wraps onto a second line instead of spilling out of the button.
const sizes = {
  sm: 'min-h-9 rounded-[9px] px-3 py-1.5 text-13',
  md: 'min-h-11 rounded-xl px-[18px] py-2 text-15',
  lg: 'min-h-12 rounded-xl px-5 py-2 text-base',
  xl: 'min-h-[58px] rounded-[14px] px-6 py-2.5 text-19',
}

export type ButtonStyle = { variant?: keyof typeof variants; size?: keyof typeof sizes }

/** Button look, also for links that act as buttons ("Join now"). */
export const buttonClass = ({ variant = 'primary', size = 'md' }: ButtonStyle = {}, className?: string) =>
  cn(
    'inline-flex items-center justify-center gap-2 text-center font-extrabold leading-tight',
    press,
    'disabled:cursor-not-allowed disabled:border-transparent disabled:bg-surface-2 disabled:text-zinc-500',
    variants[variant],
    sizes[size],
    className,
  )
