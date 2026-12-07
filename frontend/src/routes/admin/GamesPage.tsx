import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useGamingReport } from '@/features/office/queries'
import { Change } from '@/features/reports/Change'
import { GamingBreakdown } from '@/features/reports/GamingBreakdown'
import { ReportControls } from '@/features/reports/ReportControls'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { Card } from '@/shared/ui/Card'
import { SearchField } from '@/shared/ui/Fields'
import { StatTile } from '@/shared/ui/Stat'

const columns = ['staked', 'won', 'result', 'cashback'] as const

/** How this counter's players played, player by player, with the cashback they got (the gaming report of a counter). */
export default function GamesPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { period, range, previous } = useReportPeriod()
  const [query, setQuery] = useState('')
  const report = useGamingReport(range).data
  const before = useGamingReport(previous).data?.totals
  const byPlayer = (report?.rows ?? []).map((r) => ({
    name: r.name,
    id: r.id,
    staked: fromMillimes(r.stakesMillimes),
    won: fromMillimes(r.winsMillimes),
    cashback: fromMillimes(r.cashbackMillimes),
  }))
  const shown = byPlayer.filter((p) => `${p.name} ${p.id}`.toLowerCase().includes(query.trim().toLowerCase()))
  const total = (key: 'stakesMillimes' | 'ggrMillimes' | 'cashbackMillimes') => fromMillimes(report?.totals[key] ?? 0)

  return (
    <>
      <PageHeader title={t('backOffice.nav.games')}>
        <ReportControls
          periods={['last14', 'thisMonth']}
          csv={{
            name: `games-${period}`,
            rows: () => [
              [t('admin.games.cols.player'), 'ID', ...columns.map((c) => t(`admin.games.cols.${c}`))],
              ...shown.map((p) => [p.name, p.id, p.staked, p.won, p.won - p.staked, p.cashback]),
            ],
          }}
        />
      </PageHeader>
      <PageBody>
        <div className="grid grid-cols-[repeat(auto-fit,minmax(190px,1fr))] gap-3.5">
          <StatTile
            label={t('admin.games.activePlayers')}
            value={f.count(report?.totals.playersActive ?? 0)}
            caption={t('admin.games.activeCaption')}
            change={<Change now={report?.totals.playersActive ?? 0} before={before?.playersActive} />}
          />
          <StatTile
            label={t('superAdmin.gaming.stakes')}
            value={f.amount(total('stakesMillimes'))}
            caption={t('common.tnd')}
            change={<Change now={report?.totals.stakesMillimes ?? 0} before={before?.stakesMillimes} />}
          />
          <StatTile
            tone="red"
            label={t('superAdmin.gaming.gross')}
            value={f.amount(total('ggrMillimes'))}
            caption={t('superAdmin.gaming.grossCaption')}
            change={<Change now={report?.totals.ggrMillimes ?? 0} before={before?.ggrMillimes} plain />}
          />
          <StatTile
            label={t('superAdmin.gaming.cashback')}
            value={f.amount(total('cashbackMillimes'))}
            caption={t('admin.games.cashbackCaption')}
            change={<Change now={report?.totals.cashbackMillimes ?? 0} before={before?.cashbackMillimes} upIsGood={false} />}
          />
          <StatTile
            tone="light"
            label={t('superAdmin.gaming.net')}
            value={f.amount(total('ggrMillimes') - total('cashbackMillimes'))}
            caption={t('common.tnd')}
            change={<Change now={(report?.totals.ggrMillimes ?? 0) - (report?.totals.cashbackMillimes ?? 0)} before={before && before.ggrMillimes - before.cashbackMillimes} plain />}
          />
        </div>

        <GamingBreakdown report={report} />

        <Card aria-labelledby="bpl-h" className="overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-800 px-5 py-3.5">
            <h2 id="bpl-h" className="text-lg font-extrabold">
              {t('admin.games.byPlayer')}
            </h2>
            <SearchField
              className="w-[280px] max-w-full"
              label={t('admin.counter.findPlayer')}
              placeholder={t('admin.counter.findPlayer')}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </div>
          <div className="overflow-x-auto">
            <table className="data-table min-w-[820px]">
              <thead>
                <tr>
                  <th scope="col">{t('admin.games.cols.player')}</th>
                  {columns.map((c) => (
                    <th key={c} scope="col" className="text-end">
                      {t(`admin.games.cols.${c}`)}
                    </th>
                  ))}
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
                {shown.map((p) => {
                  const result = p.won - p.staked
                  return (
                    <tr key={p.id}>
                      <th scope="row">
                        <span className="flex flex-col">
                          <span>{p.name}</span>
                          <span className="text-13 font-normal text-zinc-400">{p.id}</span>
                        </span>
                      </th>
                      <td className="text-end">{f.amount(p.staked, { cents: true })}</td>
                      <td className="text-end">{f.amount(p.won, { cents: true })}</td>
                      <td className={cn('text-end font-extrabold', result > 0 && 'text-green-400')}>{f.amount(result, { cents: true, signed: true })}</td>
                      <td className="text-end">{f.amount(p.cashback, { cents: true })}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <p className="border-t border-line px-5 py-4 text-sm text-zinc-400">{t('admin.games.footnote', { shown: shown.length, total: byPlayer.length })}</p>
        </Card>
      </PageBody>
    </>
  )
}
