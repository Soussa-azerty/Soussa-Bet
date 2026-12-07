import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useChangeMyPassword } from '@/features/office/queries'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { ApiError, errorKey } from '@/shared/api/client'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { OtpField } from '@/shared/ui/Fields'
import { PasswordField } from '@/shared/ui/PasswordField'

type Errors = Partial<Record<'current' | 'next' | 'repeat' | 'code', string>>

/** Owner Settings › Your password: the owner replaces their own password, confirmed with the 2-step code. */
export default function ChangePasswordPage() {
  const { t } = useTranslation()
  const [fields, setFields] = useState({ current: '', next: '', repeat: '' })
  const [code, setCode] = useState('')
  // New boxes after a change, so the used code doesn't linger.
  const [codeKey, setCodeKey] = useState(0)
  const [errors, setErrors] = useState<Errors>({})
  const [done, setDone] = useState(false)
  const change = useChangeMyPassword()
  const set = (key: keyof typeof fields) => (event: { target: { value: string } }) => {
    setFields({ ...fields, [key]: event.target.value })
    setDone(false)
  }

  // POST /office/me/password: the API checks the current password and the code again.
  const submit = (event: FormEvent) => {
    event.preventDefault()
    const found: Errors = {}
    if (!fields.current) found.current = t('common.validation.password')
    if (fields.next.length < 8) found.next = t('backOffice.passwordShort')
    else if (fields.next === fields.current) found.next = t('owner.password.same')
    if (fields.repeat !== fields.next) found.repeat = t('owner.password.mismatch')
    if (!/^\d{6}$/.test(code)) found.code = t('backOffice.codeError')
    setErrors(found)
    if (Object.keys(found).length) return
    change.mutate(
      { current: fields.current, next: fields.next, totpCode: code },
      {
        onSuccess: () => {
          setFields({ current: '', next: '', repeat: '' })
          setDone(true)
        },
        onError: (e) => {
          const fields = e instanceof ApiError ? (e.details as { fields?: Record<string, string>; reason?: string } | undefined) : undefined
          if (fields?.reason === 'TOTP_INVALID') setErrors({ code: t('common.errors.codeInvalid') })
          else if (fields?.fields?.current) setErrors({ current: t('common.validation.currentPassword') })
          else if (fields?.fields?.next) setErrors({ next: t('backOffice.passwordShort') })
          else setErrors({ code: t(errorKey(e)) })
        },
        onSettled: () => {
          setCode('')
          setCodeKey((k) => k + 1)
        },
      },
    )
  }

  return (
    <>
      <PageHeader title={t('owner.password.title')} back={{ to: '/owner/settings', label: t('owner.password.back') }} crumb={t('backOffice.nav.settings')} />
      <PageBody>
        <Card className="max-w-[560px]">
          <form noValidate onSubmit={submit} className="flex flex-col gap-4 p-[22px]">
            <p className="text-15 text-zinc-400">{t('owner.password.intro')}</p>
            <PasswordField compact label={t('owner.password.current')} autoComplete="current-password" value={fields.current} onChange={set('current')} error={errors.current} />
            <PasswordField
              compact
              label={t('owner.password.next')}
              autoComplete="new-password"
              hint={t('owner.password.hint')}
              value={fields.next}
              onChange={set('next')}
              error={errors.next}
            />
            <PasswordField compact label={t('owner.password.repeat')} autoComplete="new-password" value={fields.repeat} onChange={set('repeat')} error={errors.repeat} />
            <div className="flex flex-col gap-2">
              <OtpField key={codeKey} legend={t('owner.addFunds.code')} onChange={setCode} />
              {errors.code && <p className="text-sm font-semibold text-brand-light">{errors.code}</p>}
            </div>
            {done && (
              <Alert tone="success" title={t('owner.password.done')}>
                <Link to="/owner/settings" className="font-bold underline">
                  {t('owner.password.back')}
                </Link>
              </Alert>
            )}
            <Button type="submit" size="lg" className="self-start" disabled={change.isPending}>
              {t('owner.password.submit')}
            </Button>
          </form>
        </Card>
      </PageBody>
    </>
  )
}
