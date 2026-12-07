import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { z } from 'zod'
import { requestPasswordReset } from '@/features/auth/api'
import { Turnstile } from '@/features/auth/Turnstile'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { BRAND } from '@/shared/config'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { mobileSchema } from '@/shared/lib/validation'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Icon } from '@/shared/ui/Icon'
import { TextField } from '@/shared/ui/TextField'

const resetSchema = z.object({
  mobile: mobileSchema,
})

const steps = ['check', 'set', 'sms'] as const

/** Players can't change their own password (brief §04): they ask the account team for a reset. */
export function ForgotPasswordPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const reset = useMutation({ mutationFn: requestPasswordReset })
  const [turnstileToken, setTurnstileToken] = useState('')
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm({ resolver: zodResolver(resetSchema), defaultValues: { mobile: '' } })
  const fieldError = (message?: string) => message && t(message as 'common.validation.mobile')

  return (
    <div className="flex w-full max-w-[960px] flex-wrap items-stretch gap-5">
      <form
        noValidate
        onSubmit={handleSubmit((values) => reset.mutate({ ...values, turnstileToken: turnstileToken || undefined }))}
        className="flex min-w-0 flex-[3_1_420px] flex-col gap-[18px] rounded-[26px] border border-zinc-800 bg-surface p-6 shadow-[0_30px_60px_rgba(0,0,0,0.5)] sm:px-[38px] sm:py-[34px]"
      >
        <Link to="/login" className="inline-flex items-center gap-1.5 self-start text-15 font-bold text-zinc-300 hover:text-white">
          <Icon name="chevronLeft" size={16} />
          {t('auth.forgot.back')}
        </Link>
        <div className="flex flex-col gap-2">
          <h1 className="font-display text-52 font-black uppercase leading-[0.92]">{t('auth.forgot.title')}</h1>
          <p className="text-17 leading-snug text-zinc-300">{t('auth.forgot.intro')}</p>
        </div>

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

        <Turnstile key={reset.submittedAt} onToken={setTurnstileToken} />

        <Button type="submit" size="xl" disabled={reset.isPending}>
          {reset.isPending ? t('auth.forgot.submitting') : t('auth.forgot.submit')}
        </Button>

        {reset.isSuccess && (
          <Alert tone="success" title={t('auth.forgot.sentTitle', { reference: reset.data.reference, time: f.dateTime(reset.data.createdAt) })}>
            {t('auth.forgot.sentBody', { mobile: ltr(reset.data.maskedMobile) })}
          </Alert>
        )}
        {reset.isError && <Alert tone="danger" title={t(errorKey(reset.error), { brand: BRAND })} />}
      </form>

      <aside className="flex min-w-0 flex-[2_1_300px] flex-col gap-[18px] rounded-[26px] border border-zinc-800 bg-ink p-6 sm:p-[30px]">
        <h2 className="font-display text-30 font-black uppercase">{t('auth.forgot.nextTitle')}</h2>
        <ol className="flex flex-col gap-4">
          {steps.map((step, i) => (
            <li key={step} className="flex gap-3">
              <span
                className={cn(
                  'flex size-8 shrink-0 items-center justify-center rounded-full font-extrabold',
                  i === 0 ? 'bg-brand' : 'border border-zinc-700 bg-surface-2',
                )}
              >
                {i + 1}
              </span>
              <span className="text-base leading-snug">
                <strong>{t(`auth.forgot.steps.${step}.title`)}</strong>
                <br />
                <span className="text-zinc-400">{t(`auth.forgot.steps.${step}.body`)}</span>
              </span>
            </li>
          ))}
        </ol>
        <div className="mt-auto flex flex-col gap-1.5 rounded-[14px] border border-zinc-800 bg-surface px-4 py-3.5 text-15 leading-snug">
          <strong>{t('auth.forgot.hurryTitle')}</strong>
          <span className="text-zinc-300">{t('auth.forgot.hurryBody')}</span>
        </div>
        <p className="text-13 leading-snug text-zinc-500">{t('auth.forgot.smallPrint')}</p>
      </aside>
    </div>
  )
}
