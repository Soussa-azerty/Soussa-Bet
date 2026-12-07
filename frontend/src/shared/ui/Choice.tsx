import { useId, type ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'
import { press } from './styles'

// Selection controls are native radios/checkboxes styled with CSS, so they switch without any app logic.
// Pass `value` and `onChange` where the page acts on the choice (filters, amounts); leave them out and the control keeps its own state.

type Option = { value: string; label: ReactNode; disabled?: boolean }

type Choose = { value?: string; defaultValue?: string; onChange?: (value: string) => void }

/** Props for one radio of a group: controlled when the group has a `value`. */
const radio = (option: Option, { value, defaultValue, onChange }: Choose) => ({
  value: option.value,
  checked: value === undefined ? undefined : option.value === value,
  defaultChecked: value === undefined ? option.value === defaultValue : undefined,
  onChange: () => onChange?.(option.value),
  disabled: option.disabled,
})

const focusRing = 'peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand-light'

const lightChip = 'peer-checked:border-zinc-100 peer-checked:bg-zinc-100 peer-checked:text-ground'
const brandChip = 'peer-checked:border-brand peer-checked:bg-brand peer-checked:text-white'
const chipTones = {
  light: lightChip,
  brand: brandChip,
  phoneBrand: cn(lightChip, 'max-md:peer-checked:border-brand max-md:peer-checked:bg-brand max-md:peer-checked:text-white'),
}

/**
 * Filter pills ("All · Funds · Settings"): one selected at a time. `scroll` keeps them on one line that scrolls sideways (phones).
 * The UI kit's selected pill is white; `tone="brand"` makes it red (casino designs), `phoneBrand` only on phones (history designs).
 */
export function ChipGroup({
  label,
  options,
  value,
  defaultValue,
  onChange,
  scroll = false,
  tone = 'light',
  dots = false,
  className,
}: Choose & {
  label: string
  options: Option[]
  scroll?: boolean
  tone?: keyof typeof chipTones
  /** Shows a radio dot in each pill ("Break length" in the safer gambling design). */
  dots?: boolean
  className?: string
}) {
  const name = useId()
  return (
    <div role="radiogroup" aria-label={label} className={cn('flex gap-2', scroll ? 'overflow-x-auto p-0.5 [scrollbar-width:none]' : 'flex-wrap', className)}>
      {options.map((option) => (
        // The ::after grows the 40px pill's hit area to 44px (touch minimum) without changing its look; p-0.5 on the scroller leaves it room.
        <label key={option.value} className="group/chip relative cursor-pointer after:absolute after:inset-x-0 after:-inset-y-0.5">
          <input type="radio" name={name} {...radio(option, { value, defaultValue, onChange })} className="peer sr-only" />
          <span
            className={cn(
              'flex h-10 items-center gap-2 whitespace-nowrap rounded-full border border-zinc-700 px-3.5 text-sm font-bold text-zinc-100 hover:bg-surface-2 active:bg-surface-2',
              press,
              chipTones[tone],
              focusRing,
            )}
          >
            {dots && <span aria-hidden="true" className="size-3.5 shrink-0 rounded-full bg-zinc-100 group-has-checked/chip:border-4 group-has-checked/chip:border-brand" />}
            {option.label}
          </span>
        </label>
      ))}
    </div>
  )
}

/** Two or three options in a pill track ("Send · Take back", "Real money · Demo"). */
export function Segmented({ label, options, value, defaultValue, onChange, className }: Choose & { label: string; options: Option[]; className?: string }) {
  const name = useId()
  return (
    <div role="radiogroup" aria-label={label} className={cn('flex gap-1 rounded-xl border border-zinc-800 bg-ink p-1', className)}>
      {options.map((option) => (
        // Like ChipGroup: the ::after grows the 40px option's hit area to 44px, inside the track's padding.
        <label key={option.value} className="relative flex-1 cursor-pointer after:absolute after:inset-x-0 after:-inset-y-0.5">
          <input type="radio" name={name} {...radio(option, { value, defaultValue, onChange })} className="peer sr-only" />
          <span
            className={cn(
              'flex h-10 items-center justify-center whitespace-nowrap rounded-[9px] px-[18px] text-15 font-bold text-zinc-200 active:bg-surface-2',
              'peer-checked:bg-brand peer-checked:font-extrabold peer-checked:text-white',
              press,
              focusRing,
            )}
          >
            {option.label}
          </span>
        </label>
      ))}
    </div>
  )
}

/** Preset amounts as equal buttons; one picked at a time. */
export function QuickPicks({
  label,
  options,
  value,
  defaultValue,
  onChange,
  columns = 4,
  className,
}: Choose & {
  label: string
  options: Option[]
  columns?: number
  className?: string
}) {
  const name = useId()
  return (
    <div role="radiogroup" aria-label={label} className={cn('grid gap-2', className)} style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}>
      {options.map((option) => (
        <label key={option.value} className="relative cursor-pointer">
          <input type="radio" name={name} {...radio(option, { value, defaultValue, onChange })} className="peer sr-only" />
          <span
            className={cn(
              'flex h-[46px] items-center justify-center rounded-xl border border-zinc-800 bg-surface-2 text-15 font-extrabold text-white active:bg-zinc-700',
              'peer-checked:border-zinc-100 peer-checked:bg-zinc-100 peer-checked:text-ground',
              press,
              focusRing,
            )}
          >
            {option.label}
          </span>
        </label>
      ))}
    </div>
  )
}

/** Whole-card radio choice ("SA-01 · Tunis North … 1,232,000 TND"); turns red when chosen. */
export function RadioCard({
  name,
  defaultChecked,
  checked,
  onChange,
  children,
  className,
}: {
  name: string
  defaultChecked?: boolean
  checked?: boolean
  onChange?: () => void
  children: ReactNode
  className?: string
}) {
  return (
    <label
      className={cn(
        'flex cursor-pointer items-center gap-3.5 rounded-[14px] border-2 border-zinc-800 bg-ground px-4 py-3.5 has-checked:border-brand has-checked:bg-brand-wash',
        className,
      )}
    >
      <input type="radio" name={name} defaultChecked={defaultChecked} checked={checked} onChange={onChange} className="size-5 shrink-0 accent-brand" />
      {children}
    </label>
  )
}

/** On/off switch with a label and an optional line of explanation. */
type Checkable = { defaultChecked?: boolean; checked?: boolean; onChange?: (checked: boolean) => void }

export function Toggle({ label, description, className, ...check }: { label: string; description?: string; className?: string } & Checkable) {
  return (
    <label className={cn('flex min-h-[52px] cursor-pointer items-center justify-between gap-3.5', className)}>
      <span className="flex flex-col gap-0.5">
        <span className="text-15 font-bold">{label}</span>
        {description && <span className="text-13 font-normal text-zinc-400">{description}</span>}
      </span>
      <SwitchTrack {...check} />
    </label>
  )
}

function SwitchTrack({ label, defaultChecked, checked, onChange, disabled }: { label?: string; disabled?: boolean } & Checkable) {
  return (
    <span className="relative h-[30px] w-[52px] shrink-0">
      <input
        type="checkbox"
        role="switch"
        aria-label={label}
        defaultChecked={defaultChecked}
        checked={checked}
        onChange={onChange && ((event) => onChange(event.target.checked))}
        disabled={disabled}
        className="peer sr-only"
      />
      <span aria-hidden="true" className={cn('absolute inset-0 rounded-full bg-zinc-700 transition-colors peer-checked:bg-brand peer-disabled:opacity-60', focusRing)} />
      <span aria-hidden="true" className="absolute start-[3px] top-[3px] size-6 rounded-full bg-white transition-all peer-checked:start-[25px]" />
    </span>
  )
}

/** On/off switch with no visible label (a cell in a settings table); `label` is read by screen readers. */
export function Switch({ label, disabled, ...check }: { label: string; disabled?: boolean } & Checkable) {
  return (
    <label className={cn('inline-flex', disabled ? 'cursor-not-allowed' : 'cursor-pointer')}>
      <SwitchTrack label={label} disabled={disabled} {...check} />
    </label>
  )
}

/** Checkbox drawn as a pill ("Sports", "Casino" …). */
export function CheckChip({ label, defaultChecked, checked, onChange }: { label: string } & Checkable) {
  return (
    // The ::after grows the 40px pill's hit area to 44px (touch minimum) without changing its look; 3px, as it starts inside the border.
    <label className="relative inline-flex h-10 cursor-pointer items-center gap-2 rounded-full border border-zinc-700 px-3.5 text-sm font-bold after:absolute after:inset-x-0 after:-inset-y-[3px]">
      <input
        type="checkbox"
        defaultChecked={defaultChecked}
        checked={checked}
        onChange={onChange && ((event) => onChange(event.target.checked))}
        className="size-[18px] accent-brand"
      />
      {label}
    </label>
  )
}
