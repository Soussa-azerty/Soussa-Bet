import { governorates } from '@/shared/lib/governorates'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { apiErrors, checkNewAccount } from '@/features/office/newAccount'
import { newActionKey, useCreateAdmin, useOverview } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { makePassword } from '@/shared/lib/password'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, FormSection } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { SelectField } from '@/shared/ui/Fields'
import { BalanceTile } from '@/shared/ui/Stat'
import { input, label } from '@/shared/ui/styles'
import { TextField } from '@/shared/ui/TextField'

const abilities = ['players', 'payOut', 'reports', 'ask'] as const

type Errors = Partial<Record<string, string>>
const blank = { adminName: '', address: '', governorate: governorates[0]!, managerName: '', mobile: '', password: '' }

/** A super admin opens a new counter: shop, manager sign-in, and the cash it starts with (POST /office/admins). */
export default function CreateAdminPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const session = useSession().data
  const overview = useOverview()
  const create = useCreateAdmin()
  const balance = fromMillimes(overview.data?.balanceMillimes ?? 0)
  const [form, setForm] = useState({ ...blank, password: makePassword() })
  const [openingText, setOpeningText] = useState(f.amount(20_000))
  const [errors, setErrors] = useState<Errors>({})
  const [created, setCreated] = useState<{ name: string; amount: number } | null>(null)
  // One key per counter: kept if the same form is sent again after a lost connection.
  const [actionKey, setActionKey] = useState<string | null>(null)
  const opening = f.parse(openingText)
  const shownOpening = Number.isFinite(opening) ? opening : 0
  const fullName = form.adminName || '[Admin name]'
  const set = (key: keyof typeof form) => (event: { target: { value: string } }) => {
    setForm({ ...form, [key]: event.target.value })
    setCreated(null)
    setActionKey(null)
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const found = checkNewAccount(t, {
      required: { adminName: form.adminName, address: form.address, managerName: form.managerName },
      mobile: form.mobile,
      password: form.password,
      opening,
      // Until the balance has loaded the server alone decides (INSUFFICIENT_FUNDS).
      balance: overview.data ? balance : Infinity,
    })
    setErrors(found)
    if (Object.keys(found).length) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    create.mutate(
      { ...form, openingFundsMillimes: toMillimes(opening), key },
      {
        onSuccess: (r) => {
          setCreated({ name: `${r.id} · ${form.adminName}`, amount: opening })
          setActionKey(null)
          setForm({ ...blank, password: makePassword() })
        },
        onError: (e) => setErrors(apiErrors(t, e, 'openingFundsMillimes')),
      },
    )
  }

  return (
    <>
      <PageHeader title={t('superAdmin.admins.create')} back={{ to: '/super-admin/admins', label: t('superAdmin.createAdmin.back') }}>
        <BalanceTile label={t('backOffice.myBalance')} value={f.money(balance)} />
      </PageHeader>
      <PageBody>
        <form noValidate onSubmit={submit} className="flex flex-wrap items-start gap-5">
          <div className="flex min-w-0 flex-[999_1_520px] flex-col gap-4">
            {errors.form && <Alert tone="danger" title={errors.form} />}
            {created && (
              <Alert tone="success" title={t('superAdmin.createAdmin.done', { name: created.name, amount: f.money(created.amount) })}>
                <Link to="/super-admin/admins" className="font-bold underline">
                  {t('backOffice.nav.admins')}
                </Link>
              </Alert>
            )}
            <FormSection legend={t('superAdmin.createAdmin.shop')} grid>
              <TextField compact label={t('superAdmin.createAdmin.adminName')} value={form.adminName} onChange={set('adminName')} error={errors.adminName} />
              <div className={label}>
                {t('superAdmin.createAdmin.code')}
                <span className="flex h-12 items-center rounded-xl border border-dashed border-zinc-700 px-3.5 text-base font-normal text-zinc-300">
                  {t('superAdmin.createAdmin.codeValue', { code: '••••' })}
                </span>
              </div>
              <TextField compact className="col-span-full" label={t('superAdmin.createAdmin.address')} placeholder="[Street, number]" value={form.address} onChange={set('address')} error={errors.address} />
              <SelectField label={t('superAdmin.createAdmin.governorate')} value={form.governorate} onChange={set('governorate')}>
                {governorates.map((g) => (
                  <option key={g}>{g}</option>
                ))}
              </SelectField>
            </FormSection>

            <FormSection legend={t('superAdmin.createAdmin.manager')} grid>
              <TextField compact label={t('superAdmin.createAdmin.managerName')} placeholder="[Manager name]" value={form.managerName} onChange={set('managerName')} error={errors.managerName} />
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
              <p className="col-span-full text-13 text-zinc-400">{t('superAdmin.createAdmin.signInNote')}</p>
            </FormSection>

            <FormSection legend={t('superAdmin.createAdmin.openingFunds')}>
              <div className="flex flex-wrap items-stretch gap-2.5">
                <label
                  className={cn(
                    'flex h-[60px] min-w-0 flex-[1_1_220px] items-center rounded-xl border bg-ground px-4 focus-within:ring-2 focus-within:ring-brand-light/60',
                    errors.opening ? 'border-brand-light' : 'border-zinc-700',
                  )}
                >
                  <span className="sr-only">{t('superAdmin.createAdmin.openingFundsLabel')}</span>
                  <input
                    type="text"
                    inputMode="decimal"
                    value={openingText}
                    onChange={(event) => {
                      setOpeningText(event.target.value)
                      setCreated(null)
                    }}
                    className="min-w-0 flex-1 bg-transparent font-display text-34 font-black text-white outline-none"
                  />
                  <span className="font-bold text-zinc-400">{t('common.tnd')}</span>
                </label>
                <QuickPicks
                  className="w-[268px] max-w-full"
                  columns={3}
                  label={t('owner.addFunds.quickAmounts')}
                  value={String(opening)}
                  onChange={(value) => setOpeningText(f.amount(Number(value)))}
                  options={[10_000, 20_000, 50_000].map((v) => ({ value: String(v), label: f.amount(v) }))}
                />
              </div>
              {errors.opening && <p className="text-sm font-semibold text-brand-light">{errors.opening}</p>}
              <p className="text-13 text-zinc-400">{t('superAdmin.createAdmin.limitNote')}</p>
            </FormSection>

            <Button type="submit" size="xl" disabled={create.isPending}>
              {t('superAdmin.createAdmin.submit', { amount: f.money(shownOpening) })}
            </Button>
          </div>

          <aside className="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
            <section aria-labelledby="new-h" className="flex flex-col gap-3 rounded-[18px] bg-zinc-100 p-5 text-ground">
              <h2 id="new-h" className="text-13 font-extrabold uppercase tracking-[1.6px] text-zinc-700">
                {t('superAdmin.createAdmin.newAdmin')}
              </h2>
              <span className="font-display text-30 font-black leading-none">{fullName}</span>
              <span className="self-start rounded-[5px] border border-ground px-[7px] py-[3px] text-11 font-extrabold uppercase tracking-[1.2px]">
                {t('backOffice.roles.admin')}
              </span>
              <dl className="grid grid-cols-[auto_1fr] gap-x-3.5 gap-y-1.5 text-sm">
                <dt className="text-zinc-700">{t('backOffice.cols.reportsTo')}</dt>
                <dd className="font-bold">{session?.name}</dd>
                <dt className="text-zinc-700">{t('superAdmin.createAdmin.startsWith')}</dt>
                <dd className="font-bold">{f.money(shownOpening)}</dd>
                <dt className="text-zinc-700">{t('superAdmin.createAdmin.balanceAfter')}</dt>
                <dd className="font-bold">{f.money(balance - shownOpening)}</dd>
              </dl>
            </section>
            <Card className="flex flex-col gap-2.5 p-5">
              <h2 className="text-base font-extrabold">{t('superAdmin.createAdmin.canTitle')}</h2>
              <ul className="flex list-disc flex-col gap-1.5 ps-5 text-sm text-zinc-300">
                {abilities.map((a) => (
                  <li key={a}>{t(`superAdmin.createAdmin.can.${a}`)}</li>
                ))}
              </ul>
            </Card>
          </aside>
        </form>
      </PageBody>
    </>
  )
}
