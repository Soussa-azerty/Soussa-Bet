import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { Turnstile } from '@/features/auth/Turnstile'
import { useStartSignup, useVerifySignup } from '@/features/player/account'
import { errorKey } from '@/shared/api/client'
import { cn } from '@/shared/lib/cn'
import { mobileSchema } from '@/shared/lib/validation'
import { Alert } from '@/shared/ui/Alert'
import { PasswordField } from '@/shared/ui/PasswordField'
import { TextField } from '@/shared/ui/TextField'
import { SignupShell } from './Signup'
import { SignupMobileCodeStep } from './SignupMobileCodeStep'
import { isEmail, passwordStrength, useSignupDraft } from './signupDraft'

type Errors = Partial<Record<'mobile' | 'email' | 'password', string>>

/**
 * Create account · step 1: mobile number, email and password (the sign-in details). Continue texts a code to the
 * mobile (behind Turnstile); the code proves the number before the next step.
 */
export default function SignupAccountPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { draft, update, password, setPassword, verificationToken, setVerificationToken } = useSignupDraft()
  const [errors, setErrors] = useState<Errors>({})
  const [turnstileToken, setTurnstileToken] = useState('')
  const [challengeId, setChallengeId] = useState('')
  const [code, setCode] = useState('')
  const start = useStartSignup()
  const verify = useVerifySignup()
  const strength = passwordStrength(password)
  const digits = draft.mobile.replace(/\D/g, '')

  const sendCode = () => start.mutate({ mobile: digits, turnstileToken }, { onSuccess: (r) => setChallengeId(r.challengeId) })

  const submit = () => {
    if (challengeId) {
      verify.mutate(
        { challengeId, mobile: digits, code: code.replace(/\D/g, '') },
        {
          onSuccess: (r) => {
            setVerificationToken(r.verificationToken)
            navigate('/signup/details')
          },
        },
      )
      return
    }
    const found: Errors = {}
    if (!mobileSchema.safeParse(draft.mobile).success) found.mobile = t('common.validation.mobile')
    if (!isEmail(draft.email)) found.email = t('auth.signup.errors.email')
    if (password.length < 8) found.password = t('auth.signup.errors.password')
    setErrors(found)
    if (Object.keys(found).length) return
    if (verificationToken) navigate('/signup/details') // proven already, this visit
    else sendCode()
  }

  return (
    <SignupShell
      step={1}
      title={t('auth.signup.account.title')}
      intro={t('auth.signup.account.intro')}
      onSubmit={submit}
      nextLabel={challengeId ? t('auth.signup.code.verify') : t('auth.signup.continue')}
    >
      {challengeId ? (
        <SignupMobileCodeStep
          mobile={draft.mobile}
          code={code}
          onCode={setCode}
          error={verify.error}
          onResend={sendCode}
          onChange={() => {
            setChallengeId('')
            setCode('')
            verify.reset()
          }}
        />
      ) : (
        <>
          <TextField
            label={t('auth.mobile')}
            type="tel"
            inputMode="numeric"
            autoComplete="tel-national"
            leading="🇹🇳 +216"
            placeholder="20 123 456"
            value={draft.mobile}
            onChange={(event) => {
              update({ mobile: event.target.value })
              setVerificationToken('') // another number needs its own code
            }}
            error={errors.mobile}
          />
          <TextField
            label={t('account.personal.email')}
            type="email"
            autoComplete="email"
            placeholder="name@email.com"
            value={draft.email}
            onChange={(event) => update({ email: event.target.value })}
            error={errors.email}
          />
          <div className="flex flex-col gap-2.5">
            <PasswordField label={t('auth.password')} autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} error={errors.password} />
            {/* One segment per rule met: length, mixed case, a number, a symbol. */}
            <span aria-hidden="true" className="grid grid-cols-4 gap-1.5">
              {Array.from({ length: 4 }, (_, i) => (
                <span key={i} className={cn('h-1 rounded-full', i >= strength ? 'bg-zinc-800' : strength === 4 ? 'bg-green-500' : 'bg-brand')} />
              ))}
            </span>
            <p className="text-sm text-zinc-400">{t('auth.signup.account.passwordHint')}</p>
          </div>
        </>
      )}
      {/* Outside both steps: sending the code again needs its own token, and can be refused too. */}
      <Turnstile key={start.submittedAt} onToken={setTurnstileToken} />
      {start.error ? <Alert tone="danger" title={t(errorKey(start.error))} /> : null}
    </SignupShell>
  )
}
