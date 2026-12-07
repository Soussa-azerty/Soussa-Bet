import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { apiErrors, checkNewAccount, type NewAccountErrors } from '@/features/office/newAccount'
import { newActionKey, useCreateSuperAdmin, useOverview } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { makePassword } from '@/shared/lib/password'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { FormSection } from '@/shared/ui/Card'
import { AmountField } from '@/shared/ui/Fields'
import { BalanceTile } from '@/shared/ui/Stat'
import { input, label } from '@/shared/ui/styles'
import { TextField } from '@/shared/ui/TextField'

const blank = { name: '', region: '', mobile: '', password: '' }

/** The owner opens a region: a super admin, its sign-in, and the funds it starts with (POST /office/super-admins). */
export default function CreateSuperAdminPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const overview = useOverview()
  const create = useCreateSuperAdmin()
  const reserve = fromMillimes(overview.data?.balanceMillimes ?? 0)
  const [form, setForm] = useState({ ...blank, password: makePassword() })
  const [openingText, setOpeningText] = useState('')
  const [errors, setErrors] = useState<NewAccountErrors>({})
  const [created, setCreated] = useState<string | null>(null)
  const [actionKey, setActionKey] = useState<string | null>(null)
  const opening = f.parse(openingText)
  const set = (key: keyof typeof form) => (event: { target: { value: string } }) => {
    setForm({ ...form, [key]: event.target.value })
    setCreated(null)
    setActionKey(null)
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    // The same checks as Create admin; the opening funds come from the reserve.
    const found = checkNewAccount(t, { required: { name: form.name, region: form.region }, mobile: form.mobile, password: form.password, opening, balance: overview.data ? reserve : Infinity })
    setErrors(found)
    if (Object.keys(found).length) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    create.mutate(
      { ...form, openingFundsMillimes: toMillimes(opening), key },
      {
        onSuccess: (r) => {
          setCreated(`${r.id} · ${form.name}`)
          setActionKey(null)
          setForm({ ...blank, password: makePassword() })
          setOpeningText('')
        },
        onError: (e) => setErrors(apiErrors(t, e, 'openingFundsMillimes')),
      },
    )
  }

  return (
    <>
      <PageHeader title={t('owner.createSuperAdmin.title')} back={{ to: '/owner/network', label: t('owner.createSuperAdmin.back') }}>
        <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(reserve)} />
      </PageHeader>
      <PageBody>
        <form noValidate onSubmit={submit} className="flex max-w-[720px] flex-col gap-4">
          {errors.form && <Alert tone="danger" title={errors.form} />}
          {created && (
            <Alert tone="success" title={t('owner.createSuperAdmin.done', { name: created })}>
              <Link to="/owner/network" className="font-bold underline">
                {t('backOffice.nav.network')}
              </Link>
            </Alert>
          )}
          <FormSection legend={t('owner.createSuperAdmin.region')} grid>
            <TextField compact label={t('owner.createSuperAdmin.name')} value={form.name} onChange={set('name')} error={errors.name} />
            <TextField compact label={t('owner.createSuperAdmin.regionName')} value={form.region} onChange={set('region')} error={errors.region} />
          </FormSection>
          <FormSection legend={t('owner.createSuperAdmin.signIn')} grid>
            <TextField
              compact
              type="tel"
              inputMode="tel"
              label={t('superAdmin.createAdmin.mobile')}
              leading="+216"
              placeholder="[PHONE]"
              value={form.mobile}
              onChange={set('mobile')}
              error={errors.mobile}
            />
            <div className="flex flex-col gap-2">
              <label className={label}>
                {t('superAdmin.createAdmin.startPassword')}
                <span className="flex gap-2">
                  <input
                    type="text"
                    value={form.password}
                    onChange={set('password')}
                    aria-invalid={errors.password ? true : undefined}
                    className={cn(input, 'flex-1 font-normal', errors.password && 'border-brand-light')}
                  />
                  <Button variant="outline" size="sm" className="shrink-0" onClick={() => setForm({ ...form, password: makePassword() })}>
                    {t('backOffice.generate')}
                  </Button>
                </span>
              </label>
              {errors.password && <p className="text-sm font-semibold text-brand-light">{errors.password}</p>}
            </div>
          </FormSection>
          <FormSection legend={t('superAdmin.createAdmin.openingFunds')}>
            <AmountField
              label={t('superAdmin.createAdmin.openingFundsLabel')}
              value={openingText}
              onChange={(event) => {
                setOpeningText(event.target.value)
                setCreated(null)
                setActionKey(null)
              }}
              error={errors.opening}
            />
          </FormSection>
          <Button type="submit" size="xl" className="self-start" disabled={create.isPending}>
            {t('owner.createSuperAdmin.submit')}
          </Button>
        </form>
      </PageBody>
    </>
  )
}
