import { useState } from 'react'
import type { TFunction } from 'i18next'
import { Trans, useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useFormat } from '@/i18n/useFormat'
import { ltr } from '@/shared/lib/bidi'
import { ageOn } from '@/shared/lib/validation'
import { Alert } from '@/shared/ui/Alert'
import { Checkbox } from '@/shared/ui/Checkbox'
import { Icon } from '@/shared/ui/Icon'
import { useSignup } from '@/features/player/account'
import { ApiError, errorKey } from '@/shared/api/client'
import { SignupShell } from './Signup'
import { useSignupDraft } from './signupDraft'

/** Create account · step 3: check the details, accept the terms. The one-device rule is stated before joining. */
export default function SignupConfirmPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const navigate = useNavigate()
  const { draft, update, password, verificationToken, clear } = useSignupDraft()
  const signup = useSignup()
  const [terms, setTerms] = useState(false)
  const [problem, setProblem] = useState<'terms' | 'missing' | null>(null)
  const age = ageOn(`${draft.day}/${draft.month}/${draft.year}`)
  const born = age === null ? null : new Date(Date.UTC(Number(draft.year), Number(draft.month) - 1, Number(draft.day), 12)).toISOString()
  const details = [
    [t('auth.signup.confirm.name'), `${draft.firstName} ${draft.lastName}`.trim() || '—'],
    [t('auth.mobile'), draft.mobile ? ltr(`+216 ${draft.mobile}`) : '—'],
    [t('account.personal.dob'), born ? f.date(born) : '—'],
    [t('account.personal.governorate'), draft.governorate || '—'],
  ]

  // The account opens under the chosen counter and this browser is signed in; the flow ends on Verification, its next step.
  const create = () => {
    const missing =
      !password || !verificationToken || !draft.mobile || !draft.firstName || !draft.lastName || age === null || !draft.governorate || !draft.address || !draft.counterId
    const found = missing ? 'missing' : terms ? null : 'terms'
    setProblem(found)
    if (found) return
    const pad = (s: string) => s.padStart(2, '0')
    signup.mutate(
      {
        verificationToken,
        email: draft.email.trim() || undefined,
        password,
        firstName: draft.firstName.trim(),
        lastName: draft.lastName.trim(),
        dob: `${draft.year}-${pad(draft.month)}-${pad(draft.day)}`,
        governorate: draft.governorate,
        address: draft.address.trim(),
        counterId: draft.counterId,
        offer: 'none', // no welcome offer for now (user, 2026-12-07)
        marketing: draft.marketing,
        termsAccepted: true,
      },
      {
        onSuccess: () => {
          clear()
          navigate('/account/verification')
        },
      },
    )
  }

  return (
    <SignupShell step={3} title={t('auth.signup.confirm.title')} back="/signup/details" onSubmit={create} nextLabel={t('auth.signup.confirm.create')}>
      <section aria-labelledby="your-details" className="rounded-[14px] border border-zinc-800 bg-ground">
        <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
          <h2 id="your-details" className="text-15 font-extrabold">
            {t('auth.signup.stepNames.details')}
          </h2>
          {/* A 44px target around the short word; the negative margins keep the text and the row where they were. */}
          <Link to="/signup/details" className="-my-3 -me-3 inline-flex min-h-11 items-center px-3 text-sm font-bold text-brand-light">
            {t('auth.signup.confirm.edit')}
          </Link>
        </div>
        <dl className="grid grid-cols-2 gap-x-5 gap-y-2.5 px-4 py-3 text-15">
          {details.map(([label, value]) => (
            <div key={label}>
              <dt className="text-13 text-zinc-400">{label}</dt>
              <dd className="mt-0.5 font-bold">{value}</dd>
            </div>
          ))}
        </dl>
      </section>

      <p className="flex gap-3 rounded-[14px] border border-zinc-800 bg-surface-2 px-3.5 py-3 text-sm leading-snug text-zinc-300">
        <Icon name="phone" size={20} className="shrink-0 text-brand-light" />
        <span>
          <strong className="text-white">{t('auth.signup.confirm.oneDevice')}</strong> {t('auth.signup.confirm.oneDeviceBody')}
        </span>
      </p>

      <div className="flex flex-col gap-1">
        <Checkbox
          compact
          checked={terms}
          onChange={(event) => {
            setTerms(event.target.checked)
            setProblem(null)
          }}
          aria-invalid={problem === 'terms' ? true : undefined}
          label={
            <span>
              <Trans
                i18nKey="auth.signup.confirm.terms"
                components={{ terms: <Link to="/terms" className="font-bold text-brand-light" />, privacy: <Link to="/privacy" className="font-bold text-brand-light" /> }}
              />
            </span>
          }
        />
        <Checkbox compact label={t('auth.signup.confirm.marketing')} checked={draft.marketing} onChange={(event) => update({ marketing: event.target.checked })} />
      </div>
      {problem === 'terms' && <Alert tone="danger" title={t('auth.signup.errors.terms')} />}
      {signup.error ? <Alert tone="danger" title={refusal(t, signup.error)} /> : null}
      {problem === 'missing' && (
        <Alert tone="danger" title={t('auth.signup.errors.missing')}>
          <Link to="/signup" className="font-bold underline">
            {t('auth.signup.stepNames.account')}
          </Link>
        </Alert>
      )}
    </SignupShell>
  )
}

/** The message for a refused sign-up: the field's own words when the API names one (the code expired, say). */
function refusal(t: TFunction, error: unknown) {
  const fields = error instanceof ApiError ? (error.details as { fields?: Record<string, string> } | undefined)?.fields : undefined
  const key = fields && Object.values(fields)[0]
  return key ? t(key, { defaultValue: t('common.errors.generic') }) : t(errorKey(error))
}
