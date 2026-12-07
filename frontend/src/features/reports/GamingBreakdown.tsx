import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import type { z } from 'zod'
import { useFormat } from '@/i18n/useFormat'
import { fromMillimes } from '@/shared/api/money'
import type { zGamingReport } from '@/shared/api/generated/zod.gen'
import { cn } from '@/shared/lib/cn'
import { Card } from '@/shared/ui/Card'
import { TrendChart } from './TrendChart'

type Report = z.infer<typeof zGamingReport>

/**
 * The gaming report's split (spec 2026-11-28 §6): stakes, wins and profit per product, the trend, and the games; each
 * game opens its own report over the same period (a link relative to the page, so every role keeps its own path).
 */
export function GamingBreakdown({ report }: { report: Report | undefined }) {
  const { t } = useTranslation()
  const f = useFormat()
  const { search } = useLocation()
  if (!report) return null
  const amount = (m: number) => f.amount(fromMillimes(m))

  return (
    <>
      <section aria-labelledby="by-product-h" className="flex flex-col gap-3">
        <h2 id="by-product-h" className="text-lg font-extrabold">
          {t('superAdmin.gaming.byProduct')}
        </h2>
        <ul className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3.5">
          {report.products.map((p) => (
            <li key={p.product} className="flex flex-col gap-2 rounded-2xl border border-zinc-800 bg-surface px-[18px] py-4">
              <h3 className="text-xs font-extrabold uppercase tracking-[1.5px] text-zinc-300">{t(`superAdmin.gaming.productNames.${p.product}`)}</h3>
              <dl className="flex flex-col gap-1 text-15 tabular-nums">
                {(
                  [
                    ['stakes', p.stakesMillimes],
                    ['wins', p.winsMillimes],
                    ['profit', p.ggrMillimes],
                  ] as const
                ).map(([key, value]) => (
                  <div key={key} className="flex justify-between gap-3">
                    <dt className="text-zinc-400">{t(`superAdmin.gaming.gameCols.${key}`)}</dt>
                    <dd className={cn(key === 'profit' && 'font-extrabold')}>{amount(value)}</dd>
                  </div>
                ))}
              </dl>
            </li>
          ))}
        </ul>
      </section>

      <Card aria-labelledby="trend-h" className="flex flex-col gap-3 p-5">
        <h2 id="trend-h" className="text-lg font-extrabold">
          {t('superAdmin.gaming.trend')}
        </h2>
        <TrendChart unit={report.series.unit} points={report.series.points} />
      </Card>

      <Card aria-labelledby="by-game-h" className="overflow-hidden">
        <h2 id="by-game-h" className="border-b border-zinc-800 px-5 py-4 text-lg font-extrabold">
          {t('superAdmin.gaming.byGame')}
        </h2>
        {report.games.length ? (
          <div className="overflow-x-auto">
            <table className="data-table min-w-[640px]">
              <thead>
                <tr>
                  {(['game', 'product', 'rounds', 'stakes', 'wins', 'profit'] as const).map((c, i) => (
                    <th key={c} scope="col" className={cn(i > 1 && 'text-end')}>
                      {t(`superAdmin.gaming.gameCols.${c}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {report.games.map((g) => (
                  <tr key={`${g.product}:${g.game}`}>
                    <th scope="row">
                      <Link to={{ pathname: g.game, search }} className="font-bold text-brand-light hover:underline">
                        {g.title}
                      </Link>
                    </th>
                    <td>{t(`superAdmin.gaming.productNames.${g.product}`)}</td>
                    <td className="text-end">{f.count(g.rounds)}</td>
                    <td className="text-end">{amount(g.stakesMillimes)}</td>
                    <td className="text-end">{amount(g.winsMillimes)}</td>
                    <td className="text-end font-extrabold">{amount(g.ggrMillimes)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="px-5 py-4 text-15 text-zinc-400">{t('superAdmin.gaming.noGames')}</p>
        )}
      </Card>
    </>
  )
}
