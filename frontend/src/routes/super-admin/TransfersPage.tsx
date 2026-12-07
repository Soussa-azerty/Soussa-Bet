import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ReportControls } from '@/features/reports/ReportControls'
import { useSession } from '@/features/auth/session'
import { useGamingReport, useLedger, useTransfersReport } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { StatTile } from '@/shared/ui/Stat'
import { fromMillimes } from '@/shared/api/money'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { Tag, type TagTone } from '@/shared/ui/Tag'

type Kind = 'topUp' | 'cashOut' | 'codeCashOut' | 'sent' | 'received' | 'returned'

const kindTone: Record<Kind, TagTone> = {
  topUp: 'light',
  cashOut: 'sent',
  codeCashOut: 'sent',
  sent: 'brand',
  received: 'outline',
  returned: 'outline',
}

type Row = { name: string; fromYou: number; returned: number; topUps: number; cashOuts: number; balance: number }
const playerKinds: Kind[] = ['topUp', 'cashOut', 'codeCashOut']

/** Money between this super admin, the admins, and the players at their counters. */
export default function TransfersPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { period, range } = useReportPeriod()
  const [admin, setAdmin] = useState('')
  const [type, setType] = useState<'all' | 'admins' | 'players'>('all')
  const me = useSession().data?.accountId
  const sent = useTransfersReport(range)
  const gaming = useGamingReport(range)
  const ledger = useLedger({ events: ['TX', 'TP', 'CC'], limit: 200, ...range })
  // Per counter: what this super admin sent and took back (transfers report), and its cash in and out (gaming report).
  const gamingOf = new Map((gaming.data?.rows ?? []).map((r) => [r.id, r]))
  const perAdmin: Row[] = (sent.data?.rows ?? []).map((r) => ({
    name: `${r.id} · ${r.name}`,
    fromYou: fromMillimes(r.sentMillimes),
    returned: fromMillimes(r.takenBackMillimes),
    topUps: fromMillimes(gamingOf.get(r.id)?.topUpsMillimes ?? 0),
    cashOuts: fromMillimes(gamingOf.get(r.id)?.cashOutsMillimes ?? 0),
    balance: fromMillimes(r.balanceMillimes),
  }))
  const adminNames = perAdmin.map((row) => row.name)
  const byAdmin = perAdmin.filter((row) => !admin || row.name === admin)
  const sum = (key: 'fromYou' | 'returned' | 'topUps' | 'cashOuts' | 'balance') => byAdmin.reduce((total, row) => total + row[key], 0)
  const name = (p?: { id: string; name: string }) => (!p ? '' : p.id === 'OWNER' ? 'owner' : p.id === me ? 'me' : `${p.id} · ${p.name}`)
  const transfers = (ledger.data?.rows ?? []).map((r) => ({
    when: r.at,
    kind: (r.type === 'TP' ? 'topUp' : r.type === 'CC' ? 'codeCashOut' : r.kind === 'take_back' ? 'returned' : r.to?.id === me ? 'received' : 'sent') as Kind,
    from: name(r.from),
    to: name(r.to),
    ref: r.ref,
    amount: fromMillimes(r.amountMillimes ?? 0),
  }))
  const inScope = transfers.filter((tr) => !admin || tr.from === admin || tr.to === admin)
  const fromOwner = inScope.filter((tr) => tr.from === 'owner' && tr.kind === 'received').reduce((total, tr) => total + tr.amount, 0)
  const shown = inScope.filter((tr) => type === 'all' || (type === 'players') === playerKinds.includes(tr.kind))
  const party = (p: string) => (p === 'owner' ? t('backOffice.roles.owner') : p === 'me' ? t('backOffice.you', { name: me }) : p)
  const dash = (n: number) => (n === 0 ? '—' : f.amount(n))
  const columns = ['fromYou', 'returned', 'topUps', 'cashOuts', 'netCash', 'balanceNow'] as const

  return (
    <>
      <PageHeader title={t('backOffice.nav.transfers')}>
        <ReportControls
          filter={{ label: t('backOffice.adminFilter'), all: t('backOffice.allAdmins'), options: adminNames, value: admin, onChange: setAdmin }}
          csv={{
            name: `transfers-${period}`,
            rows: () => [
              [t('backOffice.cols.when'), t('backOffice.cols.type'), t('backOffice.cols.fromTo'), t('backOffice.cols.ref'), t('backOffice.cols.tnd')],
              ...shown.map((tr) => [f.dateTime(tr.when), t(`superAdmin.transfers.types.${tr.kind}`), `${party(tr.from)} → ${party(tr.to)}`, tr.ref, tr.amount]),
            ],
          }}
        />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(190px,1fr))] gap-3.5">
          <StatTile label={t('superAdmin.transfers.fromOwner')} value={f.amount(admin ? 0 : fromOwner)} caption={t('superAdmin.transfers.fromOwnerCaption')} />
          <StatTile
            label={t('superAdmin.transfers.toAdmins')}
            value={f.amount(sum('fromYou'))}
            caption={t('superAdmin.transfers.toAdminsCaption', { returned: f.amount(sum('returned')) })}
          />
          <StatTile tone="red" label={t('superAdmin.transfers.topUps')} value={f.amount(sum('topUps'))} caption={t('superAdmin.transfers.topUpsCaption')} />
          <StatTile label={t('superAdmin.transfers.cashOuts')} value={f.amount(sum('cashOuts'))} caption={t('superAdmin.transfers.cashOutsCaption')} />
          <StatTile tone="light" label={t('superAdmin.transfers.netCash')} value={f.amount(sum('topUps') - sum('cashOuts'))} caption={t('superAdmin.transfers.netCashCaption')} />
        </div>

        <Card aria-labelledby="by-admin-h" className="overflow-hidden">
          <h2 id="by-admin-h" className="border-b border-zinc-800 px-5 py-4 text-lg font-extrabold">
            {t('superAdmin.transfers.byAdmin')}
          </h2>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[760px]">
              <thead>
                <tr>
                  <th scope="col">{t('backOffice.cols.admin')}</th>
                  {columns.map((c) => (
                    <th key={c} scope="col" className="text-end">
                      {t(`superAdmin.transfers.cols.${c}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {byAdmin.map((row) => (
                  <tr key={row.name}>
                    <th scope="row">{row.name}</th>
                    <td className="text-end">{dash(row.fromYou)}</td>
                    <td className="text-end">{dash(row.returned)}</td>
                    <td className="text-end">{f.amount(row.topUps)}</td>
                    <td className="text-end">{f.amount(row.cashOuts)}</td>
                    <td className="text-end font-extrabold">{f.amount(row.topUps - row.cashOuts)}</td>
                    <td className="text-end font-extrabold">{f.amount(row.balance)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <th scope="row">{t('backOffice.total')}</th>
                  <td className="text-end">{f.amount(sum('fromYou'))}</td>
                  <td className="text-end">{f.amount(sum('returned'))}</td>
                  <td className="text-end">{f.amount(sum('topUps'))}</td>
                  <td className="text-end">{f.amount(sum('cashOuts'))}</td>
                  <td className="text-end">{f.amount(sum('topUps') - sum('cashOuts'))}</td>
                  <td className="text-end">{f.amount(sum('balance'))}</td>
                </tr>
              </tfoot>
            </table>
          </div>
        </Card>

        <Card aria-labelledby="all-h" className="overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-800 px-5 py-4">
            <h2 id="all-h" className="text-lg font-extrabold">
              {t('superAdmin.transfers.all')}
            </h2>
            <ChipGroup
              label={t('superAdmin.transfers.typeFilter')}
              value={type}
              onChange={(value) => setType(value as typeof type)}
              options={(['all', 'admins', 'players'] as const).map((key) => ({ value: key, label: t(`superAdmin.transfers.filters.${key}`) }))}
            />
          </div>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[760px]">
              <thead>
                <tr>
                  <th scope="col">{t('backOffice.cols.when')}</th>
                  <th scope="col">{t('backOffice.cols.type')}</th>
                  <th scope="col">{t('backOffice.cols.fromTo')}</th>
                  <th scope="col">{t('backOffice.cols.ref')}</th>
                  <th scope="col" className="text-end">
                    {t('backOffice.cols.tnd')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {shown.length === 0 && (
                  <tr>
                    <td colSpan={5} className="text-center text-zinc-400">
                      {t('backOffice.noMatch')}
                    </td>
                  </tr>
                )}
                {shown.map((tr) => (
                  <tr key={tr.ref}>
                    <td className="whitespace-nowrap text-zinc-300">{f.dateTime(tr.when)}</td>
                    <td>
                      <Tag tone={kindTone[tr.kind]}>{t(`superAdmin.transfers.types.${tr.kind}`)}</Tag>
                    </td>
                    <td>
                      {party(tr.from)} {t('backOffice.arrow')} <strong>{party(tr.to)}</strong>
                    </td>
                    <td className="text-zinc-400">{tr.ref}</td>
                    <td className="text-end font-extrabold">{f.amount(tr.amount, { cents: true })}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </PageBody>
    </>
  )
}
