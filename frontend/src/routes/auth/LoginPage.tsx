import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useState, type ReactNode } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation } from 'react-router'
import { z } from 'zod'
import { deviceConflictSchema, endedReason, forgetEndedReason, totpRequiredSchema, type DeviceConflict } from '@/features/auth/api'
import { roleHome, useLogin, useSession } from '@/features/auth/session'
import { ChangePasswordStep, TakeoverStep, TotpStep } from '@/features/auth/SignInSteps'
import { Turnstile } from '@/features/auth/Turnstile'
import { useFormat } from '@/i18n/useFormat'
import { ApiError, errorKey } from '@/shared/api/client'
import { BRAND } from '@/shared/config'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { mobileSchema } from '@/shared/lib/validation'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Checkbox } from '@/shared/ui/Checkbox'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { Mascot } from '@/shared/ui/Logo'
import { PasswordField } from '@/shared/ui/PasswordField'
import { TextField } from '@/shared/ui/TextField'

const loginSchema = z.object({
  mobile: mobileSchema,
  password: z.string().min(1, 'common.validation.password'),
  remember: z.boolean(),
})

export function LoginPage() {
  const { t } = useTranslation()
  const location = useLocation()
  const { data: session } = useSession()
  const login = useLogin()
  // Kept across retries so the device panel stays put while "Try again" is pending.
  const [error, setError] = useState<Error | null>(null)
  const [turnstileToken, setTurnstileToken] = useState('')
  // Why the last session ended (IP change, another device…), read once; forgotten after this page has shown it.
  const [ended] = useState(endedReason)
  useEffect(() => forgetEndedReason(), [])
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm({ resolver: zodResolver(loginSchema), defaultValues: { mobile: '', password: '', remember: true } })

  // Signed in (already, or just now): go back to where the guard sent us from, else to this role's home.
  const from: unknown = location.state?.from
  if (session) return <Navigate to={typeof from === 'string' ? from : roleHome[session.role]} replace />

  const deviceInUse = error instanceof ApiError && error.code === 'DEVICE_IN_USE'
  const devices = deviceInUse ? deviceConflictSchema.safeParse(error.details).data : undefined
  const onSubmit = handleSubmit((values) => login.mutate({ ...values, turnstileToken: turnstileToken || undefined }, { onError: setError }))

  // The password was right; one more step before the session (backend Tasks 4.8–4.10).
  if (error instanceof ApiError && error.code === 'TOTP_REQUIRED') {
    return <TotpStep enrolled={totpRequiredSchema.safeParse(error.details).data?.enrolled ?? true} />
  }
  if (error instanceof ApiError && error.code === 'MUST_CHANGE_PASSWORD') return <ChangePasswordStep />
  if (devices?.takeoverChallengeId) {
    return <TakeoverStep challengeId={devices.takeoverChallengeId} remember={login.variables?.remember ?? true} />
  }
  const fieldError = (message?: string) => message && t(message as 'common.validation.mobile')

  return (
    <div className={cn('flex w-full flex-wrap items-stretch gap-5', devices ? 'max-w-[960px]' : 'max-w-[440px]')}>
      <form
        noValidate
        onSubmit={onSubmit}
        className="flex min-w-0 flex-[3_1_420px] flex-col gap-[18px] rounded-[26px] border border-zinc-800 bg-surface p-6 shadow-[0_30px_60px_rgba(0,0,0,0.5)] sm:px-[38px] sm:py-[34px]"
      >
        {/* Phones show the mascot above the card (AuthLayout) and a plain left-aligned title. */}
        <div className={cn('flex flex-col gap-2', !deviceInUse && 'md:items-center md:text-center')}>
          {!deviceInUse && <Mascot className="h-28 w-auto max-md:hidden" />}
          <h1 className="font-display text-40 font-black uppercase leading-[0.92] md:text-56">{t('auth.login.title')}</h1>
          {!deviceInUse && <p className="text-17 text-zinc-300 max-md:hidden">{t('auth.login.welcome')}</p>}
        </div>

        {deviceInUse ? (
          <Alert tone="danger" icon="phoneOff" title={t('auth.login.deviceInUseTitle')}>
            {t('auth.login.deviceInUseBody')}
          </Alert>
        ) : error ? (
          <Alert tone="danger" title={t(errorKey(error), { brand: BRAND })} />
        ) : (
          ended && <Alert tone="danger" icon="phoneOff" title={t(`auth.login.ended.${ended}`)} />
        )}

        <TextField
          label={t('auth.mobile')}
          leading="🇹🇳 +216"
          type="tel"
          inputMode="tel"
          autoComplete="tel-national"
          placeholder="20 123 456"
          error={fieldError(errors.mobile?.message)}
          {...register('mobile')}
        />
        <PasswordField label={t('auth.password')} autoComplete="current-password" error={fieldError(errors.password?.message)} {...register('password')} />

        <div className="flex flex-wrap items-center justify-between gap-x-4">
          <Checkbox label={t('auth.login.remember')} {...register('remember')} />
          <Link to="/forgot-password" className="text-15 font-bold text-brand-light underline underline-offset-2">
            {t('auth.login.forgot')}
          </Link>
        </div>

        <Turnstile key={login.submittedAt} onToken={setTurnstileToken} />

        <Button type="submit" size="xl" disabled={login.isPending}>
          {login.isPending ? t('auth.login.submitting') : deviceInUse ? t('auth.login.retry') : t('auth.login.submit')}
        </Button>

        {!deviceInUse && (
          <>
            <div className="flex items-center gap-4 text-15 text-zinc-400">
              <span className="h-px flex-1 bg-zinc-800" />
              {t('common.newHere')}
              <span className="h-px flex-1 bg-zinc-800" />
            </div>
            <Link to="/signup" className={buttonClass({ variant: 'outline', size: 'xl' })}>
              {t('auth.login.createAccount')}
            </Link>
          </>
        )}
        <p className="text-center text-sm text-zinc-400">{t('common.playResponsibly')}</p>
      </form>

      {devices && <SignedInDevices devices={devices} />}
    </div>
  )
}

function SignedInDevices({ devices: { activeDevice, thisDevice } }: { devices: DeviceConflict }) {
  const { t } = useTranslation()
  const f = useFormat()

  return (
    <aside className="flex min-w-0 flex-[2_1_300px] flex-col gap-4 rounded-[26px] border border-zinc-800 bg-ink p-6 sm:p-[30px]">
      <h2 className="font-display text-30 font-black uppercase">{t('auth.login.devicesTitle')}</h2>
      <DeviceCard active icon={activeDevice.kind === 'phone' ? 'phone' : 'monitor'} title={activeDevice.label}>
        <span className="text-zinc-400">
          {t('auth.login.ip', { ip: ltr(activeDevice.ip) })}
          {activeDevice.place && ` · ${activeDevice.place}`}
        </span>
        <span className="inline-flex items-center gap-1.5 font-bold text-green-400">
          <span aria-hidden="true" className="size-2 rounded-full bg-green-500" />
          {t('auth.login.activeSince', { time: f.dateTime(activeDevice.since) })}
        </span>
      </DeviceCard>
      <DeviceCard icon={thisDevice.kind === 'phone' ? 'phone' : 'monitor'} title={t('auth.login.thisDevice', { label: thisDevice.label })}>
        <span className="text-zinc-400">{t('auth.login.ip', { ip: ltr(thisDevice.ip) })}</span>
        <span className="font-bold text-brand-light">{t('auth.login.refused', { time: f.dateTime(thisDevice.refusedAt) })}</span>
      </DeviceCard>
      <div className="mt-auto flex flex-col gap-1.5 rounded-[14px] border border-zinc-800 bg-surface px-4 py-3.5 text-15 leading-snug">
        <strong>{t('auth.login.unknownTitle')}</strong>
        <span className="text-zinc-300">
          {t('auth.login.unknownBody')}{' '}
          <Link to="/forgot-password" className="font-bold text-brand-light underline underline-offset-2">
            {t('auth.login.resetLink')}
          </Link>{' '}
          {t('auth.login.unknownAfter')}
        </span>
      </div>
    </aside>
  )
}

function DeviceCard({ icon, title, active = false, children }: { icon: IconName; title: string; active?: boolean; children: ReactNode }) {
  return (
    <div className={cn('flex items-center gap-3.5 rounded-2xl border bg-surface p-4', active ? 'border-zinc-800' : 'border-dashed border-danger-line')}>
      <span
        className={cn(
          'flex size-[46px] shrink-0 items-center justify-center rounded-xl',
          active ? 'bg-success-tint text-green-400' : 'bg-danger-tint text-brand-light',
        )}
      >
        <Icon name={icon} size={24} />
      </span>
      <span className="flex min-w-0 flex-col gap-0.5 text-15">
        <strong className="text-17">{title}</strong>
        {children}
      </span>
    </div>
  )
}
