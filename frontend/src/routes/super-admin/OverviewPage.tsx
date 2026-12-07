import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { movementTone, type Movement } from '@/features/ledger/display'
import { useAskFunds, useGamingReport, useLedger, useNetwork, useOverview } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { amountError } from '@/shared/lib/amount'
import { Alert } from '@/shared/ui/Alert'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Button } from '@/shared/ui/Button'
import { Card, CardHeader } from '@/shared/ui/Card'
import { AmountField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { BalanceTile, StatTile } from '@/shared/ui/Stat'
import { Tag } from '@/shared/ui/Tag'
import { TextField } from '@/shared/ui/TextField'

/** Super admin home: own balance, the admins below, and asking the owner for funds. */
export default function OverviewPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useSession().data?.accountId
  const overview = useOverview()
  const network = useNetwork()
  const today = useGamingReport({})
  const latest = useLedger({ events: ['TX'], limit: 4 })
  const ask = useAskFunds()
  const [requestText, setRequestText] = useState('')
  const [reason, setReason] = useState('')
  const [requestError, setRequestError] = useState<ReturnType<typeof amountError> | ReturnType<typeof errorKey>>(null)
  const [requested, setRequested] = useState<number | null>(null)
  if (!overview.data) return overview.error ? <Alert tone="danger" title={t(errorKey(overview.error))} /> : null

  const myBalance = fromMillimes(overview.data.balanceMillimes)
  const todayByAdmin = new Map((today.data?.rows ?? []).map((r) => [r.id, r]))
  const admins = (network.data?.superAdmins.find((s) => s.id === me)?.admins ?? []).map((a) => ({
    id: a.id,
    name: `${a.id} · ${a.name}`,
    status: a.status,
    balance: fromMillimes(a.balanceMillimes),
    topUpsToday: fromMillimes(todayByAdmin.get(a.id)?.topUpsMillimes ?? 0),
    cashOutsToday: fromMillimes(todayByAdmin.get(a.id)?.cashOutsMillimes ?? 0),
  }))
  const party = (p?: { id: string; name: string }) =>
    !p ? '' : p.id === 'OWNER' ? t('backOffice.roles.owner') : p.id === me ? t('backOffice.you', { name: p.id }) : `${p.id} · ${p.name}`
  const movements = (latest.data?.rows ?? []).map((r) => ({
    key: r.ref,
    type: (r.kind === 'take_back' ? 'returned' : r.to?.id === me ? 'received' : 'sent') as Movement,
    from: party(r.from),
    to: party(r.to),
    when: r.at,
    amount: fromMillimes(r.amountMillimes ?? 0) * (r.from?.id === me ? -1 : 1),
  }))

  const askOwner = (event: FormEvent) => {
    event.preventDefault()
    const amount = f.parse(requestText)
    const problem = amountError(amount)
    setRequestError(problem)
    if (problem) return
    ask.mutate(
      { amountMillimes: toMillimes(amount), note: reason },
      {
        onSuccess: () => {
          setRequested(amount)
          setRequestText('')
          setReason('')
        },
        onError: (e) => setRequestError(errorKey(e)),
      },
    )
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.overview')}>
        <BalanceTile label={t('backOffice.myBalance')} value={f.money(myBalance)} />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(210px,1fr))] gap-3.5">
          <StatTile tone="red" label={t('backOffice.myBalance')} value={f.amount(myBalance)} caption={t('superAdmin.overview.myBalanceCaption')} />
          <StatTile
            label={t('superAdmin.overview.withAdmins')}
            value={f.amount(fromMillimes(overview.data.holdings.adminsMillimes))}
            caption={t('superAdmin.overview.withAdminsCaption', { count: overview.data.admins })}
          />
          <StatTile label={t('superAdmin.overview.topUpsToday')} value={f.amount(fromMillimes(overview.data.today.topUpsMillimes))} caption={t('superAdmin.overview.topUpsTodayCaption')} />
          <StatTile
            tone="light"
            label={t('superAdmin.overview.cashOutsToday')}
            value={f.amount(fromMillimes(overview.data.today.cashOutsMillimes))}
            caption={t('superAdmin.overview.cashOutsTodayCaption')}
          />
        </div>

        <div className="flex flex-wrap items-start gap-5">
          <Card aria-labelledby="admins-h" className="min-w-0 flex-[999_1_560px] overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-zinc-800 px-5 py-4">
              <h2 id="admins-h" className="text-lg font-extrabold">
                {t('superAdmin.overview.myAdmins')}
              </h2>
              <div className="flex gap-2">
                <Link to="/super-admin/admins/new" className={buttonClass({ variant: 'outline' })}>
                  <Icon name="plus" size={16} />
                  {t('superAdmin.admins.create')}
                </Link>
                <Link to="/super-admin/send" className={buttonClass()}>
                  {t('backOffice.nav.send')}
                </Link>
              </div>
            </div>
            <div className="overflow-x-auto">
              <table className="data-table min-w-[600px]">
                <thead>
                  <tr>
                    <th scope="col">{t('backOffice.cols.admin')}</th>
                    <th scope="col" className="text-end">
                      {t('superAdmin.overview.topUpsToday')}
                    </th>
                    <th scope="col" className="text-end">
                      {t('superAdmin.overview.cashOutsToday')}
                    </th>
                    <th scope="col" className="text-end">
                      {t('backOffice.cols.balanceTnd')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {admins.map((a) => (
                    <tr key={a.id}>
                      <td>
                        <span className="flex items-center gap-2">
                          <span className="font-bold">{a.name}</span>
                          <Tag small tone={a.status === 'active' ? 'light' : 'muted'}>
                            {t(a.status === 'active' ? 'backOffice.active' : 'backOffice.paused')}
                          </Tag>
                        </span>
                      </td>
                      <td className="text-end text-zinc-300">{f.amount(a.topUpsToday, { signed: true })}</td>
                      <td className="text-end text-zinc-300">{f.amount(-a.cashOutsToday, { signed: true })}</td>
                      <td className="text-end font-extrabold">{f.amount(a.balance)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>

          <Card aria-labelledby="req-h" className="min-w-0 flex-[1_1_300px]">
            <form noValidate onSubmit={askOwner} className="flex flex-col gap-3 p-5">
              <h2 id="req-h" className="text-lg font-extrabold">
                {t('superAdmin.overview.needFunds')}
              </h2>
              <p className="text-sm text-zinc-400">{t('superAdmin.overview.needFundsBody')}</p>
              {requested !== null && <Alert tone="success" title={t('superAdmin.overview.requestSent', { amount: f.money(requested) })} />}
              <AmountField
                size="md"
                plainLabel
                label={t('superAdmin.overview.amountRequested')}
                placeholder="0"
                value={requestText}
                onChange={(event) => {
                  setRequestText(event.target.value)
                  setRequestError(null)
                  setRequested(null)
                }}
                error={requestError && t(requestError)}
              />
              <TextField compact label={t('backOffice.reason')} placeholder={t('superAdmin.overview.reasonPlaceholder')} value={reason} onChange={(event) => setReason(event.target.value)} />
              <Button type="submit" variant="secondary" size="lg" disabled={ask.isPending}>
                {t('superAdmin.overview.sendRequest')}
              </Button>
            </form>
          </Card>
        </div>

        <Card aria-labelledby="mv-h" className="overflow-hidden">
          <CardHeader id="mv-h" title={t('superAdmin.overview.latestMovements')}>
            <Link to="/super-admin/transfers" className="text-15 font-bold text-brand-light">
              {t('superAdmin.overview.openTransfers')}
            </Link>
          </CardHeader>
          <ul className="text-15 tabular-nums">
            {movements.map((m) => (
              <li key={m.key} className="flex flex-wrap items-center gap-x-3.5 gap-y-2 border-t border-line px-5 py-3">
                <Tag tone={movementTone[m.type]} className="w-[84px] text-center">
                  {t(`backOffice.movement.${m.type}`)}
                </Tag>
                <span className="flex-[1_1_260px]">
                  {m.from} {t('backOffice.arrow')} <strong>{m.to}</strong>
                </span>
                <span className="text-zinc-400">{f.dateTime(m.when)}</span>
                <span className="w-[100px] text-end font-extrabold">{f.amount(m.amount, { signed: true })}</span>
              </li>
            ))}
          </ul>
        </Card>
      </PageBody>
    </>
  )
}
