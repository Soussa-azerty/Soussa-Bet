import { useTranslation } from 'react-i18next'
import { useCounters } from './account'

/** Sign-up's counter choice: the open counters of the governorate, one to pick (where the player tops up and cashes out). */
export function CounterPicker({ governorate, value, onChange, error }: { governorate: string; value: string; onChange: (id: string) => void; error?: string }) {
  const { t } = useTranslation()
  const counters = useCounters(governorate)
  const list = counters.data?.counters ?? []
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 text-15 font-bold">{t('auth.signup.counter.label')}</legend>
      {!governorate && <p className="text-sm text-zinc-400">{t('auth.signup.counter.pickGovernorate')}</p>}
      {governorate && counters.isSuccess && !list.length && <p className="text-sm text-zinc-400">{t('auth.signup.counter.none')}</p>}
      <div className="grid gap-2.5 sm:grid-cols-2">
        {list.map((c) => (
          <label
            key={c.id}
            className="relative flex cursor-pointer flex-col gap-0.5 rounded-[14px] border-2 border-zinc-800 bg-ground p-3.5 has-checked:border-brand has-checked:bg-danger-tint"
          >
            <input type="radio" name="counter" checked={value === c.id} onChange={() => onChange(c.id)} className="absolute end-3 top-3.5 size-[18px] accent-brand" />
            <span className="pe-7 font-extrabold">
              {c.id} · {c.name}
            </span>
            <span className="text-sm text-zinc-400">{c.address}</span>
            <span className="text-sm text-zinc-400">{c.openingHours}</span>
          </label>
        ))}
      </div>
      <span className={error ? 'text-sm font-semibold text-brand-light' : 'text-sm text-zinc-400'}>{error ?? t('auth.signup.counter.hint')}</span>
    </fieldset>
  )
}
