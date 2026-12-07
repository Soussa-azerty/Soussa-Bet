import { useTranslation } from 'react-i18next'
import { ApiError, errorKey } from '@/shared/api/client'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { TextField } from '@/shared/ui/TextField'

/**
 * Sign-up's mobile check: the 6-digit code texted to the number proves it (the step's Continue sends it). Only now
 * does the API say whether the number already has an account: the code's holder alone learns it.
 */
export function SignupMobileCodeStep({
  mobile,
  code,
  onCode,
  error,
  onResend,
  onChange,
}: {
  mobile: string
  code: string
  onCode: (code: string) => void
  error: unknown
  onResend: () => void
  onChange: () => void
}) {
  const { t } = useTranslation()
  const taken = error instanceof ApiError && error.code === 'CONFLICT' && (error.details as { reason?: string } | undefined)?.reason === 'MOBILE_TAKEN'

  return (
    <div className="flex flex-col gap-3.5">
      <h2 className="text-lg font-extrabold">{t('auth.signup.code.title')}</h2>
      <p className="text-15 text-zinc-300">{t('auth.signup.code.sentTo', { mobile: ltr(`+216 ${mobile}`) })}</p>
      <TextField
        label={t('auth.signup.code.label')}
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={7}
        value={code}
        onChange={(event) => onCode(event.target.value)}
      />
      {error ? <Alert tone="danger" title={taken ? t('auth.signup.code.taken') : t(errorKey(error))} /> : null}
      <div className="flex flex-wrap gap-2.5">
        <Button variant="outline" onClick={onResend}>
          {t('auth.signup.code.resend')}
        </Button>
        <Button variant="outline" onClick={onChange}>
          {t('auth.signup.code.change')}
        </Button>
      </div>
    </div>
  )
}
