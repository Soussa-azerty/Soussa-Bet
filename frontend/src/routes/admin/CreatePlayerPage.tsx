import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSession } from '@/features/auth/session'
import { apiErrors } from '@/features/office/newAccount'
import { newActionKey, useCounter, useCreatePlayer, usePlayerList } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { makePassword } from '@/shared/lib/password'
import { ageOn } from '@/shared/lib/validation'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { FormSection, ListCard, ListRow } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile } from '@/shared/ui/Stat'
import { input, label } from '@/shared/ui/styles'
import { TextField } from '@/shared/ui/TextField'

type Errors = Partial<Record<string, string>>
const blank = { fullName: '', dob: '', mobile: '', email: '', password: '' }
// "12 / 3 / 1998" → "1998-03-12", once ageOn has read it as a real date.
const isoDate = (dob: string) => {
  const [d = '', m = '', y = ''] = dob.split('/').map((part) => part.trim())
  return `${y}-${m.padStart(2, '0')}-${d.padStart(2, '0')}`
}

/** Staff open a player account at the counter, and can take a first top-up (POST /office/players). */
export default function CreatePlayerPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const counterName = useSession().data?.name
  const float = useCounter().data?.floatMillimes
  const myBalance = fromMillimes(float ?? 0)
  const create = useCreatePlayer()
  const recent = (usePlayerList({}).data?.players ?? []).slice(0, 3)
  const [form, setForm] = useState({ ...blank, password: makePassword() })
  const [topUpText, setTopUpText] = useState(f.amount(20, { cents: true }))
  const [errors, setErrors] = useState<Errors>({})
  // The slip keeps what the new player signs in with, after the form is cleared for the next one.
  const [created, setCreated] = useState<{ name: string; id: string; mobile: string; password: string; amount: number } | null>(null)
  // One key per account: kept if the same form is sent again after a lost connection.
  const [actionKey, setActionKey] = useState<string | null>(null)
  const topUp = topUpText.trim() ? f.parse(topUpText) : 0
  const shownTopUp = Number.isFinite(topUp) ? topUp : 0
  const age = ageOn(form.dob)
  const slip = created ?? { name: form.fullName, id: 'P-…', mobile: form.mobile, password: form.password, amount: shownTopUp }
  const edited = () => {
    setCreated(null)
    setActionKey(null)
  }
  const set = (key: keyof typeof form) => (event: { target: { value: string } }) => {
    setForm({ ...form, [key]: event.target.value })
    edited()
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const found: Errors = {}
    if (!form.fullName.trim()) found.fullName = t('backOffice.required')
    if (age === null) found.dob = t('admin.createPlayer.dobError')
    else if (age < 18) found.dob = t('admin.createPlayer.underage')
    if (!/^\d{8}$/.test(form.mobile.replace(/\s/g, ''))) found.mobile = t('common.validation.mobile')
    if (form.password.trim().length < 8) found.password = t('backOffice.passwordShort')
    // The first top-up is optional; when there is one it comes out of the counter's balance.
    if (!Number.isFinite(topUp) || topUp < 0) found.opening = t('common.validation.amount')
    // Until the balance has loaded the server alone decides (INSUFFICIENT_FUNDS).
    else if (float !== undefined && topUp > myBalance) found.opening = t('common.validation.tooMuch')
    setErrors(found)
    if (Object.keys(found).length) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    create.mutate(
      { key, ...form, dob: isoDate(form.dob), firstTopUpMillimes: toMillimes(topUp) },
      {
        onSuccess: (r) => {
          setCreated({ name: form.fullName, id: r.id, mobile: form.mobile, password: form.password, amount: shownTopUp })
          setActionKey(null)
          setForm({ ...blank, password: makePassword() })
        },
        onError: (e) => setErrors(apiErrors(t, e, 'firstTopUpMillimes')),
      },
    )
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.createPlayer')}>
        <BalanceTile label={t('backOffice.myBalance')} value={f.money(myBalance, { cents: true })} />
      </PageHeader>
      <PageBody>
        <form noValidate onSubmit={submit} className="flex flex-wrap items-start gap-5">
          <div className="flex min-w-0 flex-[999_1_520px] flex-col gap-[18px]">
            {errors.form && <Alert tone="danger" title={errors.form} />}
            {created && <Alert tone="success" title={t('admin.createPlayer.done', { name: created.name, id: created.id })} />}
            <FormSection legend={t('admin.createPlayer.who')} grid>
              <TextField compact label={t('admin.createPlayer.fullName')} value={form.fullName} onChange={set('fullName')} error={errors.fullName} />
              <div className="flex flex-col gap-2">
                <TextField compact label={t('admin.createPlayer.dob')} placeholder="DD / MM / YYYY" value={form.dob} onChange={set('dob')} error={errors.dob} />
                {!errors.dob && age !== null && age >= 18 && (
                  <span className="inline-flex items-center gap-1.5 text-13 font-semibold text-green-400">
                    <Icon name="check" size={14} />
                    {t('admin.createPlayer.adult')}
                  </span>
                )}
              </div>
              <TextField compact type="tel" inputMode="tel" label={t('auth.mobile')} leading="+216" value={form.mobile} onChange={set('mobile')} error={errors.mobile} />
              <TextField compact type="email" label={t('admin.createPlayer.email')} placeholder="name@email.com" value={form.email} onChange={set('email')} error={errors.email} />
            </FormSection>

            <FormSection legend={t('admin.createPlayer.signIn')} grid>
              <div className={label}>
                {t('admin.createPlayer.playerId')}
                <span className="flex h-12 items-center rounded-xl border border-dashed border-zinc-700 px-3.5 text-base font-normal text-zinc-300">
                  {t('admin.createPlayer.playerIdValue', { id: created?.id ?? 'P-…' })}
                </span>
              </div>
              <div className="flex flex-col gap-2">
                <label className={label}>
                  {t('admin.createPlayer.startPassword')}
                  <span className="flex gap-2">
                    <input
                      type="text"
                      value={form.password}
                      onChange={set('password')}
                      aria-invalid={errors.password ? true : undefined}
                      className={cn(input, 'flex-1 font-normal', errors.password && 'border-brand-light')}
                    />
                    <Button
                      variant="outline"
                      size="sm"
                      className="shrink-0"
                      onClick={() => {
                        setForm({ ...form, password: makePassword() })
                        edited()
                      }}
                    >
                      {t('backOffice.generate')}
                    </Button>
                  </span>
                </label>
                {errors.password && <p className="text-sm font-semibold text-brand-light">{errors.password}</p>}
              </div>
              <p className="col-span-full text-13 text-zinc-400">{t('admin.createPlayer.signInNote')}</p>
            </FormSection>

            <FormSection legend={t('admin.createPlayer.firstTopUp')}>
              <div className="flex flex-wrap items-stretch gap-2.5">
                <label
                  className={cn(
                    'flex h-14 min-w-0 flex-[1_1_200px] items-center rounded-xl border bg-ground px-4 focus-within:ring-2 focus-within:ring-brand-light/60',
                    errors.opening ? 'border-brand-light' : 'border-zinc-700',
                  )}
                >
                  <span className="sr-only">{t('admin.counter.cashReceived')}</span>
                  <input
                    type="text"
                    inputMode="decimal"
                    value={topUpText}
                    onChange={(event) => {
                      setTopUpText(event.target.value)
                      edited()
                    }}
                    className="min-w-0 flex-1 bg-transparent font-display text-30 font-black text-white outline-none"
                  />
                  <span className="font-bold text-zinc-400">{t('common.tnd')}</span>
                </label>
                <QuickPicks
                  className="w-[208px] max-w-full"
                  columns={3}
                  label={t('owner.addFunds.quickAmounts')}
                  value={String(topUp)}
                  onChange={(value) => {
                    setTopUpText(f.amount(Number(value), { cents: true }))
                    edited()
                  }}
                  options={[20, 50, 100].map((v) => ({ value: String(v), label: f.amount(v) }))}
                />
              </div>
              {errors.opening && <p className="text-sm font-semibold text-brand-light">{errors.opening}</p>}
            </FormSection>

            <Button type="submit" size="xl" disabled={create.isPending}>
              {t('admin.createPlayer.submit', { amount: f.money(shownTopUp, { cents: true }) })}
            </Button>
          </div>

          <aside className="flex min-w-0 flex-[1_1_300px] flex-col gap-4">
            {/* Printing shows only this slip (index.css, @media print). */}
            <section id="print-slip" aria-labelledby="print-h" className="flex flex-col gap-3 rounded-[18px] bg-zinc-100 p-5 text-ground">
              <h2 id="print-h" className="text-13 font-extrabold uppercase tracking-[1.6px] text-zinc-700">
                {t('admin.createPlayer.print')}
              </h2>
              <div className="flex flex-col gap-1">
                <span className="font-display text-30 font-black leading-none">{slip.name || '[Player name]'}</span>
                <span className="text-sm text-zinc-700">{t('admin.createPlayer.playerIdLine', { id: slip.id })}</span>
              </div>
              <dl className="grid grid-cols-[auto_1fr] gap-x-3.5 gap-y-1.5 text-sm">
                <dt className="text-zinc-700">{t('admin.createPlayer.signInWith')}</dt>
                <dd className="font-bold">{ltr(`+216 ${slip.mobile || '[PHONE]'}`)}</dd>
                <dt className="text-zinc-700">{t('auth.password')}</dt>
                <dd className="font-bold">{slip.password}</dd>
                <dt className="text-zinc-700">{t('backOffice.roles.admin')}</dt>
                <dd className="font-bold">{counterName}</dd>
                <dt className="text-zinc-700">{t('admin.createPlayer.startingBalance')}</dt>
                <dd className="font-bold">{f.money(slip.amount, { cents: true })}</dd>
              </dl>
              <button type="button" onClick={() => window.print()} className="h-[46px] rounded-xl border-2 border-ground text-15 font-extrabold hover:bg-white print:hidden">
                {t('admin.createPlayer.printSlip')}
              </button>
            </section>
            <ListCard title={t('admin.createPlayer.recent')}>
              {recent.map((r) => (
                <ListRow key={r.id} title={r.name} meta={r.id} value={<span className="text-13 font-normal text-zinc-400">{f.dayMonth(r.createdAt)}</span>} />
              ))}
            </ListCard>
          </aside>
        </form>
      </PageBody>
    </>
  )
}
