import { useId, type ComponentProps, type ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'

export type TextFieldProps = ComponentProps<'input'> & {
  label: string
  hint?: string
  error?: string
  /** Fixed text before the input, e.g. the +216 country code. */
  leading?: ReactNode
  /** Text or control after the input, e.g. TND or the show-password button. */
  trailing?: ReactNode
  /** Back-office size (48px); the default is the larger sign-in size. */
  compact?: boolean
}

export function TextField({ label, hint, error, leading, trailing, compact = false, id, className, ...input }: TextFieldProps) {
  const autoId = useId()
  const inputId = id ?? autoId
  const hintId = `${inputId}-hint`
  const errorId = `${inputId}-error`
  const describedBy = cn(hint && hintId, error && errorId) || undefined

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      <label htmlFor={inputId} className={cn('font-bold', compact ? 'text-sm' : 'text-15')}>
        {label}
      </label>
      <div
        // Phone numbers read left to right in every language.
        dir={input.type === 'tel' ? 'ltr' : undefined}
        className={cn(
          'flex overflow-hidden border bg-ground focus-within:ring-2 focus-within:ring-brand-light/60',
          compact ? 'h-12 rounded-xl' : 'h-[54px] rounded-[14px]',
          error ? 'border-brand-light' : 'border-zinc-700',
        )}
      >
        {leading && (
          <span className="flex items-center gap-1.5 border-e border-zinc-700 px-3.5 text-17 font-bold text-zinc-300">{leading}</span>
        )}
        <input
          id={inputId}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn('min-w-0 flex-1 bg-transparent px-4 text-zinc-100 outline-none placeholder:text-zinc-500', compact ? 'text-base' : 'text-17')}
          {...input}
        />
        {trailing}
      </div>
      {hint && (
        <p id={hintId} className="text-sm font-medium text-zinc-400">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} className="text-sm font-semibold text-brand-light">
          {error}
        </p>
      )}
    </div>
  )
}
