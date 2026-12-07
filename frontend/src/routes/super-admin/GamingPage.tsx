import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSession } from '@/features/auth/session'
import { useGamingReport } from '@/features/office/queries'
import { Change } from '@/features/reports/Change'
import { GamingBreakdown } from '@/features/reports/GamingBreakdown'
import { ReportControls } from '@/features/reports/ReportControls'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { Card } from '@/shared/ui/Card'
import { StatTile } from '@/shared/ui/Stat'

type Row = { id: string; name: string; playersActive: number; stakesMillimes: number; ggrMillimes: number; cashbackMillimes: number }

/** The rows below as the page shows them, and their totals (the filter's account, or all). */
function summarize(rows: Row[], admin: string) {
  const list = rows
    .map((r) => ({
      name: `${r.id} · ${r.name}`,
      players: r.playersActive,
      stakes: fromMillimes(r.stakesMillimes),
      ggr: fromMillimes(r.ggrMillimes),
      cashback: fromMillimes(r.cashbackMillimes),
    }))
    .filter((a) => !admin || a.name === admin)
  const total = (key: 'players' | 'stakes' | 'ggr' | 'cashback') => list.reduce((sum, a) => sum + a[key], 0)
  return { list, players: total('players'), stakes: total('stakes'), ggr: total('ggr'), cashback: total('cashback') }
}

/**
 * What players bet and won below the caller, by account below (a region's counters; the owner's super admins), by
 * product and game, with the trend; each total beside its change against the previous period.
 */
export default function GamingPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const owner = useSession().data?.role === 'owner'
  const { period, range, previous } = useReportPeriod()
  const [admin, setAdmin] = useState('')
  const report = useGamingReport(range)
  const before = useGamingReport(previous).data
  const all = (report.data?.rows ?? []).map((r) => `${r.id} · ${r.name}`)
  const now = summarize(report.data?.rows ?? [], admin)
  const was = before ? summarize(before.rows, admin) : undefined
  const byAdmin = now.list
  const { stakes, ggr, cashback, players } = now
  const byTitle = t(owner ? 'superAdmin.gaming.bySuperAdmin' : 'superAdmin.gaming.byAdmin')

  return (
    <>
      <PageHeader title={t('backOffice.nav.gaming')}>
        <ReportControls
          periods={['last14', 'thisMonth']}
          filter={{ label: t('backOffice.adminFilter'), all: t('backOffice.allAdmins'), options: all, value: admin, onChange: setAdmin }}
          csv={{
            name: `gaming-${period}`,
            rows: () => [
              [t('backOffice.cols.admin'), ...(['activePlayers', 'stakes', 'ggr', 'cashback', 'net'] as const).map((c) => t(`superAdmin.gaming.cols.${c}`))],
              ...byAdmin.map((a) => [a.name, a.players, a.stakes, a.ggr, a.cashback, a.ggr - a.cashback]),
            ],
          }}
        />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(190px,1fr))] gap-3.5">
          <StatTile label={t('superAdmin.gaming.stakes')} value={f.amount(stakes)} caption={t('superAdmin.gaming.stakesCaption')} change={<Change now={stakes} before={was?.stakes} />} />
          <StatTile
            label={t('superAdmin.gaming.winsPaid')}
            value={f.amount(stakes - ggr)}
            caption={t('common.tnd')}
            change={<Change now={stakes - ggr} before={was && was.stakes - was.ggr} upIsGood={false} />}
          />
          <StatTile tone="red" label={t('superAdmin.gaming.gross')} value={f.amount(ggr)} caption={t('superAdmin.gaming.grossCaption')} change={<Change now={ggr} before={was?.ggr} plain />} />
          <StatTile
            label={t('superAdmin.gaming.cashback')}
            value={f.amount(cashback)}
            caption={t('superAdmin.gaming.cashbackCaption')}
            change={<Change now={cashback} before={was?.cashback} upIsGood={false} />}
          />
          <StatTile
            tone="light"
            label={t('superAdmin.gaming.net')}
            value={f.amount(ggr - cashback)}
            caption={t('superAdmin.gaming.netCaption', { count: players })}
            change={<Change now={ggr - cashback} before={was && was.ggr - was.cashback} plain />}
          />
        </div>

        <GamingBreakdown report={report.data} />

        <Card aria-labelledby="ba-h" className="overflow-hidden">
          <h2 id="ba-h" className="border-b border-zinc-800 px-5 py-4 text-lg font-extrabold">
            {byTitle}
          </h2>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[720px]">
              <thead>
                <tr>
                  <th scope="col">{t(owner ? 'backOffice.roles.super_admin' : 'backOffice.cols.admin')}</th>
                  {(['activePlayers', 'stakes', 'ggr', 'cashback', 'net'] as const).map((c) => (
                    <th key={c} scope="col" className="text-end">
                      {t(`superAdmin.gaming.cols.${c}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {byAdmin.map((a) => (
                  <tr key={a.name}>
                    <th scope="row">{a.name}</th>
                    <td className="text-end">{f.count(a.players)}</td>
                    <td className="text-end">{f.amount(a.stakes)}</td>
                    <td className="text-end">{f.amount(a.ggr)}</td>
                    <td className="text-end">{f.amount(a.cashback)}</td>
                    <td className="text-end font-extrabold">{f.amount(a.ggr - a.cashback)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <th scope="row">{t('backOffice.total')}</th>
                  <td className="text-end">{f.count(players)}</td>
                  <td className="text-end">{f.amount(stakes)}</td>
                  <td className="text-end">{f.amount(ggr)}</td>
                  <td className="text-end">{f.amount(cashback)}</td>
                  <td className="text-end">{f.amount(ggr - cashback)}</td>
                </tr>
              </tfoot>
            </table>
          </div>
        </Card>
      </PageBody>
    </>
  )
}
