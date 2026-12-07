import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { CounterPicker } from '@/features/player/CounterPicker'
import { governorates } from '@/shared/lib/governorates'
import { cn } from '@/shared/lib/cn'
import { ageOn } from '@/shared/lib/validation'
import { SelectField } from '@/shared/ui/Fields'
import { input } from '@/shared/ui/styles'
import { TextField } from '@/shared/ui/TextField'
import { SignupShell } from './Signup'
import { useSignupDraft } from './signupDraft'

type Errors = Partial<Record<'firstName' | 'lastName' | 'dob' | 'governorate' | 'address' | 'counterId', string>>

/** Create account · step 2: name, date of birth (18+), governorate, address and the counter the player will use. */
export default function SignupDetailsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { draft, update } = useSignupDraft()
  const [errors, setErrors] = useState<Errors>({})
  const field = (key: 'firstName' | 'lastName' | 'address' | 'day' | 'month' | 'year') => ({
    value: draft[key],
    onChange: (event: { target: { value: string } }) => update({ [key]: event.target.value }),
  })

  const submit = () => {
    const found: Errors = {}
    if (!draft.firstName.trim()) found.firstName = t('auth.signup.errors.required')
    if (!draft.lastName.trim()) found.lastName = t('auth.signup.errors.required')
    const age = ageOn(`${draft.day}/${draft.month}/${draft.year}`)
    if (age === null) found.dob = t('auth.signup.errors.dob')
    else if (age < 18) found.dob = t('auth.signup.details.adult')
    if (!draft.governorate) found.governorate = t('auth.signup.errors.required')
    if (!draft.address.trim()) found.address = t('auth.signup.errors.required')
    if (!draft.counterId) found.counterId = t('auth.signup.counter.required')
    setErrors(found)
    if (!Object.keys(found).length) navigate('/signup/verify')
  }

  return (
    <SignupShell step={2} title={t('auth.signup.details.title')} intro={t('auth.signup.details.intro')} back="/signup" onSubmit={submit} nextLabel={t('auth.signup.continue')}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <TextField label={t('auth.signup.details.firstName')} autoComplete="given-name" error={errors.firstName} {...field('firstName')} />
        <TextField label={t('auth.signup.details.lastName')} autoComplete="family-name" error={errors.lastName} {...field('lastName')} />
      </div>
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-2 text-15 font-bold">{t('account.personal.dob')}</legend>
        <div dir="ltr" className="grid max-w-[330px] grid-cols-[90px_90px_minmax(0,130px)] gap-2.5 rtl:ms-auto">
          {(['day', 'month', 'year'] as const).map((part) => (
            <input
              key={part}
              aria-label={t(`auth.signup.details.${part}`)}
              aria-invalid={errors.dob ? true : undefined}
              inputMode="numeric"
              autoComplete={`bday-${part}`}
              maxLength={part === 'year' ? 4 : 2}
              placeholder={{ day: 'DD', month: 'MM', year: 'YYYY' }[part]}
              className={cn(input, errors.dob && 'border-brand-light')}
              {...field(part)}
            />
          ))}
        </div>
        <span className={cn('text-sm', errors.dob ? 'font-semibold text-brand-light' : 'text-zinc-400')}>{errors.dob ?? t('auth.signup.details.adult')}</span>
      </fieldset>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="flex flex-col gap-2">
          <SelectField large label={t('account.personal.governorate')} value={draft.governorate} onChange={(event) => update({ governorate: event.target.value, counterId: '' })}>
            <option value="" disabled>
              {t('auth.signup.details.choose')}
            </option>
            {governorates.map((g) => (
              <option key={g}>{g}</option>
            ))}
          </SelectField>
          {errors.governorate && <p className="text-sm font-semibold text-brand-light">{errors.governorate}</p>}
        </div>
        <TextField label={t('account.personal.address')} autoComplete="street-address" error={errors.address} {...field('address')} />
      </div>
      <CounterPicker governorate={draft.governorate} value={draft.counterId} onChange={(counterId) => update({ counterId })} error={errors.counterId} />
    </SignupShell>
  )
}
