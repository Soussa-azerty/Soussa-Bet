import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { errorKey } from '@/shared/api/client'
import { BRAND } from '@/shared/config'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { OtpField } from '@/shared/ui/Fields'
import { PasswordField } from '@/shared/ui/PasswordField'
import { changeOwnPassword, confirmTotp, confirmTotpEnrollment, enrollTotp, takeOver, type Session } from './api'
import { resetSession } from './session'

// The steps after a right password (backend Tasks 4.8–4.10). Each ends with a session; the log-in page then moves on.

function useStep<T>(call: (input: T) => Promise<Session>) {
  const queryClient = useQueryClient()
  return useMutation({ mutationFn: call, onSuccess: (session) => resetSession(queryClient, session) })
}

function StepCard({ title, body, onSubmit, children }: { title: string; body: string; onSubmit: () => void; children: ReactNode }) {
  const submit = (event: FormEvent) => {
    event.preventDefault()
    onSubmit()
  }
  return (
    <form
      noValidate
      onSubmit={submit}
      className="flex w-full max-w-[440px] flex-col gap-[18px] rounded-[26px] border border-zinc-800 bg-surface p-6 shadow-[0_30px_60px_rgba(0,0,0,0.5)] sm:px-[38px] sm:py-[34px]"
    >
      <div className="flex flex-col gap-2">
        <h1 className="font-display text-40 font-black uppercase leading-[0.92]">{title}</h1>
        <p className="text-17 text-zinc-300">{body}</p>
      </div>
      {children}
    </form>
  )
}

function ErrorAlert({ error }: { error: unknown }) {
  const { t } = useTranslation()
  return error ? <Alert tone="danger" title={t(errorKey(error), { brand: BRAND })} /> : null
}

/** A 6-digit code, then submit: the authenticator code or the SMS code. */
function CodeStep(props: { title: string; body: string; legend: string; submit: string; call: (code: string) => Promise<Session>; children?: ReactNode }) {
  const { t } = useTranslation()
  const [code, setCode] = useState('')
  const step = useStep(props.call)
  return (
    <StepCard title={props.title} body={props.body} onSubmit={() => code.length === 6 && step.mutate(code)}>
      {props.children}
      <OtpField legend={props.legend} onChange={setCode} />
      <ErrorAlert error={step.error} />
      <Button type="submit" size="xl" disabled={step.isPending || code.length < 6}>
        {step.isPending ? t('auth.login.totp.submitting') : props.submit}
      </Button>
    </StepCard>
  )
}

/** Staff second factor: the authenticator code, or on the first sign-in (and after a staff reset) setting one up. */
export function TotpStep({ enrolled }: { enrolled: boolean }) {
  const { t } = useTranslation()
  const enrollment = useQuery({ queryKey: ['totp-enrollment'], queryFn: enrollTotp, enabled: !enrolled, staleTime: Infinity, retry: false })
  if (enrolled) {
    return <CodeStep title={t('auth.login.totp.title')} body={t('auth.login.totp.body')} legend={t('auth.login.totp.code')} submit={t('auth.login.totp.submit')} call={confirmTotp} />
  }
  return (
    <CodeStep title={t('auth.login.totp.enrolTitle')} body={t('auth.login.totp.enrolBody')} legend={t('auth.login.totp.code')} submit={t('auth.login.totp.submit')} call={confirmTotpEnrollment}>
      <ErrorAlert error={enrollment.error} />
      {enrollment.data && (
        <div className="flex flex-col gap-1.5 rounded-[14px] border border-zinc-800 bg-ground px-4 py-3.5">
          <span className="text-sm font-bold">{t('auth.login.totp.key')}</span>
          {/* Grouped by four so it can be typed into the app; the link opens an authenticator app on a phone. */}
          <code dir="ltr" className="break-all font-mono text-17">
            {enrollment.data.secret.match(/.{1,4}/g)?.join(' ')}
          </code>
          <a href={enrollment.data.otpauthUri} className="text-15 font-bold text-brand-light underline underline-offset-2">
            {t('auth.login.totp.openApp')}
          </a>
        </div>
      )}
    </CodeStep>
  )
}

/** "Sign the first device out": the SMS code sent to the account's mobile. */
export function TakeoverStep({ challengeId, remember }: { challengeId: string; remember: boolean }) {
  const { t } = useTranslation()
  return (
    <CodeStep
      title={t('auth.login.takeover.title')}
      body={t('auth.login.takeover.body')}
      legend={t('auth.login.takeover.code')}
      submit={t('auth.login.takeover.submit')}
      call={(code) => takeOver({ challengeId, code, remember })}
    />
  )
}

/** After a staff reset that asked for it: the person chooses their own password. */
export function ChangePasswordStep() {
  const { t } = useTranslation()
  const [password, setPassword] = useState('')
  const [tooShort, setTooShort] = useState(false)
  const step = useStep(changeOwnPassword)
  const submit = () => {
    setTooShort(password.length < 8)
    if (password.length >= 8) step.mutate(password)
  }
  return (
    <StepCard title={t('auth.login.changePassword.title')} body={t('auth.login.changePassword.body')} onSubmit={submit}>
      <PasswordField
        label={t('auth.login.changePassword.field')}
        autoComplete="new-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={tooShort ? t('common.validation.passwordShort') : undefined}
      />
      <ErrorAlert error={step.error} />
      <Button type="submit" size="xl" disabled={step.isPending}>
        {t('auth.login.changePassword.submit')}
      </Button>
    </StepCard>
  )
}
