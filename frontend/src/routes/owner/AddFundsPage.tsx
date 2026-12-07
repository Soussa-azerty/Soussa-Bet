import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { newActionKey, useAddFunds, useLedger, useOverview } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card, ListCard, ListRow } from '@/shared/ui/Card'
import { QuickPicks } from '@/shared/ui/Choice'
import { AmountField, OtpField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile } from '@/shared/ui/Stat'
import { label } from '@/shared/ui/styles'

const quickAmounts = [50_000, 100_000, 200_000, 500_000]

/** A wrong authenticator code comes back as 403 FORBIDDEN with details.reason TOTP_INVALID. */
const isWrongCode = (error: unknown) =>
  error instanceof ApiError && (error.details as { reason?: string } | undefined)?.reason === 'TOTP_INVALID'

/** The owner puts new TND into the reserve, confirmed with the authenticator code (POST /office/reserve/additions). */
export default function AddFundsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const smallCaps = 'text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400'
  const overview = useOverview()
  const additions = useLedger({ events: ['TX'], limit: 50 })
  const add = useAddFunds()
  const [text, setText] = useState('')
  const [code, setCode] = useState('')
  // The code boxes start fresh after each attempt.
  const [codeKey, setCodeKey] = useState(0)
  const [errors, setErrors] = useState<{ amount?: ReturnType<typeof amountError>; code?: 'backOffice.codeError' | 'common.errors.codeInvalid' }>({})
  const [failed, setFailed] = useState<ReturnType<typeof errorKey> | null>(null)
  const [done, setDone] = useState<{ amount: number; ref: string } | null>(null)
  // One key per addition, kept if the same addition is retried after a lost connection.
  const [actionKey, setActionKey] = useState<string | null>(null)
  const reserve = overview.data ? fromMillimes(overview.data.balanceMillimes) : 0
  const recent = (additions.data?.rows ?? []).filter((r) => r.kind === 'reserve_addition').slice(0, 5)
  const amount = f.parse(text)
  const shown = Number.isFinite(amount) ? amount : 0

  const edit = () => {
    setDone(null)
    setFailed(null)
    setActionKey(null)
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = amountError(amount)
    const badCode = !/^\d{6}$/.test(code)
    setErrors({ amount: problem, code: badCode ? 'backOffice.codeError' : undefined })
    if (problem || badCode) return
    const key = actionKey ?? newActionKey()
    setActionKey(key)
    add.mutate(
      { amountMillimes: toMillimes(amount), totpCode: code, key },
      {
        onSuccess: (r) => {
          setDone({ amount, ref: r.ref })
          setActionKey(null)
          setText('')
        },
        onError: (e) => (isWrongCode(e) ? setErrors({ code: 'common.errors.codeInvalid' }) : setFailed(errorKey(e))),
        onSettled: () => {
          setCode('')
          setCodeKey((k) => k + 1)
        },
      },
    )
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.addFunds')}>
        <BalanceTile label={t('backOffice.ownerReserve')} value={f.money(reserve)} />
      </PageHeader>
      <PageBody>
        <div className="flex flex-wrap items-start gap-5">
          <Card className="min-w-0 flex-[999_1_520px]">
            <form noValidate onSubmit={submit} className="flex flex-col gap-[18px] p-[22px]">
              {done && (
                <Alert tone="success" title={t('owner.addFunds.done', { amount: f.money(done.amount) })}>
                  {t('backOffice.send.recorded', { ref: done.ref })}
                </Alert>
              )}
              {failed && <Alert tone="danger" title={t(failed)} />}
              <div className="flex flex-col gap-2.5">
                <AmountField
                  size="xl"
                  label={t('owner.addFunds.amount')}
                  value={text}
                  onChange={(event) => {
                    setText(event.target.value)
                    edit()
                  }}
                  error={errors.amount && t(errors.amount)}
                />
                <QuickPicks
                  label={t('owner.addFunds.quickAmounts')}
                  value={String(amount)}
                  onChange={(value) => {
                    setText(f.amount(Number(value)))
                    edit()
                  }}
                  options={quickAmounts.map((value) => ({ value: String(value), label: f.amount(value) }))}
                />
              </div>

              <div className={label}>
                {t('owner.addFunds.reference')}
                <span className="flex h-12 items-center rounded-xl border border-dashed border-zinc-700 px-3.5 text-base font-normal text-zinc-300">
                  {t('owner.addFunds.referenceValue', { ref: 'TX-…' })}
                </span>
              </div>

              <div className="flex flex-col gap-2">
                <OtpField key={codeKey} legend={t('owner.addFunds.code')} onChange={setCode} />
                {errors.code && <p className="text-sm font-semibold text-brand-light">{t(errors.code)}</p>}
              </div>

              <div className="flex flex-wrap items-center gap-x-5 gap-y-3 rounded-[14px] border border-zinc-800 bg-ground p-4 tabular-nums">
                <span className="flex flex-col">
                  <span className={smallCaps}>{t('owner.addFunds.reserveNow')}</span>
                  <span className="text-xl font-extrabold">{f.money(reserve)}</span>
                </span>
                <Icon name="arrowRight" size={22} className="text-zinc-400" />
                <span className="flex flex-col">
                  <span className={smallCaps}>{t('owner.addFunds.after')}</span>
                  <span className="font-display text-32 font-black leading-none">{f.money(reserve + shown)}</span>
                </span>
              </div>

              <Button type="submit" size="xl" disabled={add.isPending}>
                {t('owner.addFunds.submit', { amount: f.money(shown) })}
              </Button>
            </form>
          </Card>

          <aside className="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
            <section className="flex flex-col gap-2 rounded-[18px] bg-zinc-100 p-5 text-ground">
              <h2 className="text-lg font-extrabold">{t('owner.addFunds.staysTitle')}</h2>
              <p className="text-sm text-zinc-700">{t('owner.addFunds.staysBody')}</p>
              <Link to="/owner/send" className="mt-1.5 self-start text-15 font-extrabold text-brand-deep underline">
                {t('backOffice.nav.send')}
              </Link>
            </section>
            <ListCard
              title={t('owner.addFunds.recent')}
              footer={
                <Link to="/owner/ledger" className="text-brand-light">
                  {t('backOffice.openLedger')}
                </Link>
              }
            >
              {recent.map((r) => (
                <ListRow key={r.ref} title={f.dateTime(r.at)} meta={r.ref} value={f.amount(fromMillimes(r.amountMillimes ?? 0), { signed: true })} />
              ))}
            </ListCard>
          </aside>
        </div>
      </PageBody>
    </>
  )
}
