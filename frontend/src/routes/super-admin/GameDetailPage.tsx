import { useTranslation } from 'react-i18next'
import { useLocation, useParams } from 'react-router'
import { useGameReport } from '@/features/office/queries'
import { Change } from '@/features/reports/Change'
import { ReportControls } from '@/features/reports/ReportControls'
import { useReportPeriod } from '@/features/reports/usePeriod'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { NotFoundPage } from '@/routes/NotFoundPage'
import { ApiError } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { Card } from '@/shared/ui/Card'
import { StatTile } from '@/shared/ui/Stat'

const cols = ['rounds', 'stakes', 'wins', 'profit'] as const

/**
 * One game's report (GET /office/reports/games/{game}, piece 6) for the owner, a super admin or a counter: its totals
 * with their change against the previous period, its days, and the accounts directly below; over the same period as
 * the report it was opened from (the URL carries it).
 */
export default function GameDetailPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const { game = '' } = useParams()
  const { pathname, search } = useLocation()
  const { period, range, previous } = useReportPeriod()
  const report = useGameReport(game, range)
  const before = useGameReport(game, previous).data?.totals
  if (report.error instanceof ApiError && report.error.status === 404) return <NotFoundPage />
  const data = report.data
  const amount = (m: number) => f.amount(fromMillimes(m))
  type Play = { rounds: number; stakesMillimes: number; winsMillimes: number; ggrMillimes: number }
  const cells = (p: Play) => [f.count(p.rounds), amount(p.stakesMillimes), amount(p.winsMillimes), amount(p.ggrMillimes)]
  const head = (first: string) => (
    <thead>
      <tr>
        <th scope="col">{first}</th>
        {cols.map((c) => (
          <th key={c} scope="col" className="text-end">
            {t(`superAdmin.gaming.gameCols.${c}`)}
          </th>
        ))}
      </tr>
    </thead>
  )

  return (
    <>
      <PageHeader title={data?.title ?? game} crumb={t('superAdmin.game.crumb')} back={{ to: pathname.replace(/\/[^/]+$/, '') + search, label: t('superAdmin.game.back') }}>
        <ReportControls
          periods={['last14', 'thisMonth']}
          csv={{
            name: `game-${game}-${period}`,
            rows: () => [[t('superAdmin.gaming.gameCols.date'), ...cols.map((c) => t(`superAdmin.gaming.gameCols.${c}`))], ...(data?.days ?? []).map((d) => [d.date, ...cells(d)])],
          }}
        />
      </PageHeader>
      <PageBody>
        {data && (
          <>
            <div className="grid grid-cols-[repeat(auto-fit,minmax(190px,1fr))] gap-3.5">
              <StatTile label={t('superAdmin.gaming.gameCols.rounds')} value={f.count(data.totals.rounds)} change={<Change now={data.totals.rounds} before={before?.rounds} />} />
              <StatTile
                label={t('superAdmin.gaming.gameCols.stakes')}
                value={amount(data.totals.stakesMillimes)}
                caption={t('common.tnd')}
                change={<Change now={data.totals.stakesMillimes} before={before?.stakesMillimes} />}
              />
              <StatTile
                label={t('superAdmin.gaming.gameCols.wins')}
                value={amount(data.totals.winsMillimes)}
                caption={t('common.tnd')}
                change={<Change now={data.totals.winsMillimes} before={before?.winsMillimes} upIsGood={false} />}
              />
              <StatTile
                tone="red"
                label={t('superAdmin.gaming.gameCols.profit')}
                value={amount(data.totals.ggrMillimes)}
                caption={t('common.tnd')}
                change={<Change now={data.totals.ggrMillimes} before={before?.ggrMillimes} plain />}
              />
            </div>
            {[
              { id: 'game-days-h', title: t('superAdmin.game.byDay'), first: t('superAdmin.gaming.gameCols.date'), rows: data.days.map((d) => ({ key: d.date, name: f.date(d.date), play: d })) },
              { id: 'game-rows-h', title: t('superAdmin.game.byAccount'), first: t('backOffice.cols.account'), rows: data.rows.map((r) => ({ key: r.id, name: `${r.id} · ${r.name}`, play: r })) },
            ].map((table) => (
              <Card key={table.id} aria-labelledby={table.id} className="overflow-hidden">
                <h2 id={table.id} className="border-b border-zinc-800 px-5 py-4 text-lg font-extrabold">
                  {table.title}
                </h2>
                <div className="overflow-x-auto">
                  <table className="data-table min-w-[560px]">
                    {head(table.first)}
                    <tbody>
                      {table.rows.map((row) => (
                        <tr key={row.key}>
                          <th scope="row">{row.name}</th>
                          {cells(row.play).map((v, i) => (
                            <td key={cols[i]} className="text-end">
                              {v}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </Card>
            ))}
          </>
        )}
      </PageBody>
    </>
  )
}
