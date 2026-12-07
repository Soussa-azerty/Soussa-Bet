import { useId, useRef, useState, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/shared/lib/cn'
import { Icon } from './Icon'
import { eyebrow, input, label as labelLook } from './styles'

/** Search box with a magnifier; `label` is read by screen readers. */
export function SearchField({ label, className, ...props }: Omit<ComponentProps<'input'>, 'type'> & { label: string }) {
  return (
    <label className={cn('flex h-[42px] items-center gap-2.5 rounded-xl border border-zinc-700 bg-surface px-3.5', className)}>
      <Icon name="search" size={16} className="shrink-0 text-zinc-400" />
      <input type="search" aria-label={label} className="min-w-0 flex-1 bg-transparent text-sm text-zinc-100 outline-none placeholder:text-zinc-500" {...props} />
    </label>
  )
}

const largeSelect =
  'h-[54px] w-full cursor-pointer rounded-[14px] border border-zinc-700 bg-ground px-4 text-17 font-normal text-zinc-100 outline-none focus:ring-2 focus:ring-brand-light/60'

/** Native select under a label; `large` matches a full-size TextField (54px) in forms that mix the two. */
export function SelectField({ label, large = false, children, className, ...props }: ComponentProps<'select'> & { label: string; large?: boolean }) {
  return (
    <label className={cn(large ? 'flex flex-col gap-2 text-15 font-bold' : labelLook, className)}>
      {label}
      <select className={large ? largeSelect : cn(input, 'cursor-pointer px-3 font-normal')} {...props}>
        {children}
      </select>
    </label>
  )
}

const amountSizes = {
  xl: { box: 'h-[76px] px-5', text: 'text-5xl' },
  lg: { box: 'h-[70px] px-5', text: 'text-44' },
  md: { box: 'h-[54px] px-3.5', text: 'text-26' },
}

/** Large money input in the display font, with the currency on the end side. `error` is a translated message shown under it. */
export function AmountField({
  label,
  size = 'lg',
  plainLabel = false,
  error,
  ...input
}: Omit<ComponentProps<'input'>, 'size'> & {
  label: string
  size?: keyof typeof amountSizes
  /** A normal field label instead of the small uppercase one. */
  plainLabel?: boolean
  error?: string | null
}) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="flex flex-col gap-2.5">
      <label htmlFor={id} className={plainLabel ? 'text-sm font-bold' : eyebrow}>
        {label}
      </label>
      <div
        className={cn(
          'flex items-center rounded-[14px] border bg-ground focus-within:ring-2 focus-within:ring-brand-light/60',
          error ? 'border-brand-light' : 'border-zinc-700',
          amountSizes[size].box,
        )}
      >
        <input
          id={id}
          type="text"
          inputMode="decimal"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className={cn('min-w-0 flex-1 bg-transparent font-display font-black text-white outline-none placeholder:text-zinc-600', amountSizes[size].text)}
          {...input}
        />
        <span className="text-lg font-extrabold text-zinc-400">{t('common.tnd')}</span>
      </div>
      {error && (
        <p id={`${id}-error`} className="text-sm font-semibold text-brand-light">
          {error}
        </p>
      )}
    </div>
  )
}

/**
 * Six one-digit boxes for a 2-step or SMS code; `filled` digits start shown and the next empty box is highlighted.
 * Typing a digit moves to the next box, Backspace on an empty box goes back, and a pasted code fills them all. `onChange` gets the code so far.
 */
export function OtpField({ legend, filled = [], onChange }: { legend: string; filled?: string[]; onChange?: (code: string) => void }) {
  const { t } = useTranslation()
  const [digits, setDigits] = useState(() => Array.from({ length: 6 }, (_, i) => filled[i] ?? ''))
  const boxes = useRef<Array<HTMLInputElement | null>>([])
  const next = digits.indexOf('')

  const set = (from: number, typed: string) => {
    const incoming = typed.replace(/\D/g, '').split('')
    const updated = digits.map((d, i) => (i >= from && i - from < incoming.length ? (incoming[i - from] ?? d) : d))
    if (!typed) updated[from] = ''
    setDigits(updated)
    onChange?.(updated.join(''))
    if (incoming.length) boxes.current[Math.min(from + incoming.length, 5)]?.focus()
  }

  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 text-sm font-bold">{legend}</legend>
      <div dir="ltr" className="flex gap-2">
        {digits.map((digit, i) => (
          <input
            key={i}
            ref={(box) => {
              boxes.current[i] = box
            }}
            aria-label={t('common.digit', { n: i + 1 })}
            inputMode="numeric"
            autoComplete={i === 0 ? 'one-time-code' : 'off'}
            value={digit}
            // Typing into a filled box replaces its digit, wherever the caret was.
            onChange={(event) => set(i, digit ? event.target.value.replace(digit, '') : event.target.value)}
            onKeyDown={(event) => event.key === 'Backspace' && !digit && i > 0 && boxes.current[i - 1]?.focus()}
            className={cn(
              'h-[58px] w-[52px] min-w-0 rounded-xl bg-ground text-center text-2xl font-extrabold text-white outline-none focus:ring-2 focus:ring-brand-light/60',
              i === next ? 'border-2 border-brand' : 'border border-zinc-700',
            )}
          />
        ))}
      </div>
    </fieldset>
  )
}
