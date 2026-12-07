import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSession } from '@/features/auth/session'
import { counterRow, type CounterKind as Kind } from '@/features/office/counter'
import { useLedger, useTransfersReport } from '@/features/office/queries'
import { ReportControls } from '@/features/reports/ReportControls'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { StatTile } from '@/shared/ui/Stat'
import { Tag, type TagTone } from '@/shared/ui/Tag'

const kindTone: Record<Kind, TagTone> = { topUp: 'light', cashOut: 'sent', codeCashOut: 'sent', received: 'outline', returned: 'outline' }
const filterKinds = { all: null, topUps: ['topUp'], cashOuts: ['cashOut', 'codeCashOut'], superAdmin: ['received', 'returned'] } as const satisfies Record<
  string,
  readonly Kind[] | null
>
type Filter = keyof typeof filterKinds

/** Cash in and out of this counter, and what the super admin sent or took back. */
export default function TransfersPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useSession().data?.accountId
  const { period, range } = useReportPeriod()
  const [staff, setStaff] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const totals = useTransfersReport(range).data?.counter
  // shortcut: the period's latest 200 movements; page with nextCursor once a counter does more in a fortnight.
  const ledger = useLedger({ events: ['TP', 'WD', 'CC', 'TX'], limit: 200, ...range })
  const all = (ledger.data?.rows ?? []).flatMap((r) => counterRow(r, me) ?? [])
  const staffNames = [...new Set(all.map((r) => r.staff).filter(Boolean))]
  const allowed: readonly Kind[] | null = filterKinds[filter]
  const rows = all.filter((r) => (!staff || r.staff === staff) && (!allowed || allowed.includes(r.kind)))
  const cash = (n?: number) => (n === undefined ? <span className="text-zinc-600">—</span> : f.amount(n, { cents: true }))
  const label = (kind: Kind) => t(kind === 'received' ? 'backOffice.movement.received' : `superAdmin.transfers.types.${kind}`)
  const tiles = {
    fromSa: fromMillimes(totals?.receivedMillimes ?? 0),
    topUps: fromMillimes(totals?.topUpsMillimes ?? 0),
    cashOuts: fromMillimes(totals?.cashOutsMillimes ?? 0),
  }

  return (
    <>
      <PageHeader title={t('backOffice.nav.transfers')}>
        <ReportControls
          filter={{ label: t('admin.transfers.staff'), all: t('admin.transfers.allStaff'), options: staffNames, value: staff, onChange: setStaff }}
          csv={{
            name: `counter-transfers-${period}`,
            rows: () => [
              [t('backOffice.cols.when'), t('backOffice.cols.type'), t('admin.transfers.cols.who'), t('backOffice.cols.ref'), t('admin.transfers.cols.cashIn'), t('admin.transfers.cols.cashOut')],
              ...rows.map((r) => [f.dateTime(r.when), label(r.kind), `${r.who} ${r.id}`.trim(), r.ref, r.cashIn ?? '', r.cashOut ?? '']),
            ],
          }}
        />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3.5">
          <StatTile label={t('admin.transfers.fromSa')} value={f.amount(tiles.fromSa)} caption={t('admin.transfers.fromSaCaption')} />
          <StatTile tone="red" label={t('admin.transfers.topUps')} value={f.amount(tiles.topUps)} caption={t('admin.transfers.topUpsCaption')} />
          <StatTile label={t('admin.transfers.cashOuts')} value={f.amount(tiles.cashOuts)} caption={t('admin.transfers.cashOutsCaption')} />
          <StatTile tone="light" label={t('admin.transfers.netCash')} value={f.amount(tiles.topUps - tiles.cashOuts)} caption={t('admin.transfers.netCashCaption')} />
        </div>

        <Card aria-labelledby="tr-h" className="overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-800 px-5 py-4">
            <h2 id="tr-h" className="text-lg font-extrabold">
              {t('admin.transfers.title')}
            </h2>
            <ChipGroup
              label={t('backOffice.cols.type')}
              value={filter}
              onChange={(value) => setFilter(value as Filter)}
              options={(['all', 'topUps', 'cashOuts', 'superAdmin'] as const).map((key) => ({ value: key, label: t(`admin.transfers.filters.${key}`) }))}
            />
          </div>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[860px]">
              <thead>
                <tr>
                  <th scope="col">{t('backOffice.cols.when')}</th>
                  <th scope="col">{t('backOffice.cols.type')}</th>
                  <th scope="col">{t('admin.transfers.cols.who')}</th>
                  <th scope="col">{t('backOffice.cols.ref')}</th>
                  <th scope="col">{t('admin.transfers.cols.staff')}</th>
                  <th scope="col" className="text-end">
                    {t('admin.transfers.cols.cashIn')}
                  </th>
                  <th scope="col" className="text-end">
                    {t('admin.transfers.cols.cashOut')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.length === 0 && (
                  <tr>
                    <td colSpan={7} className="text-center text-zinc-400">
                      {t('backOffice.noMatch')}
                    </td>
                  </tr>
                )}
                {rows.map((r) => (
                  <tr key={r.ref}>
                    <td className="whitespace-nowrap text-zinc-300">{f.dateTime(r.when)}</td>
                    <td>
                      <Tag tone={kindTone[r.kind]}>{label(r.kind)}</Tag>
                    </td>
                    <td>
                      <span className="flex flex-col">
                        <span className="font-bold">{r.who}</span>
                        <span className="text-13 text-zinc-400">{r.id || t('admin.transfers.notDrawer')}</span>
                      </span>
                    </td>
                    <td className="text-zinc-400">{r.ref}</td>
                    <td className="text-zinc-300">{r.staff || '—'}</td>
                    <td className="text-end font-extrabold">{cash(r.cashIn)}</td>
                    <td className="text-end font-extrabold">{cash(r.cashOut)}</td>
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
