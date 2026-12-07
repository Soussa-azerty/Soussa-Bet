import { useEffect, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useGameRounds, type GameKind } from '@/features/casino/api'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { fromMillimes } from '@/shared/api/money'
import { ltr } from '@/shared/lib/bidi'
import { cn } from '@/shared/lib/cn'
import { tunisDay } from '@/shared/lib/period'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'

type Filter = 'all' | 'slots' | 'crash' | 'table' | 'live'
const filterKinds: Record<Filter, GameKind[]> = { all: [], slots: ['slots', 'jackpot'], crash: ['crash'], table: ['table'], live: ['live'] }
const rangeDays = { today: 1, last7: 7, last30: 30 }
type Range = keyof typeof rangeDays

/** Every casino round played in the period (Tunis days), with stake, win and net; the day's net losses feed tomorrow's cashback. */
export default function GameHistoryPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [filter, setFilter] = useState<Filter>('all')
  const [range, setRange] = useState<Range>('today')
  // The clock moves on while the page stays open, so "today" turns over at Tunis midnight.
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 60_000)
    return () => clearInterval(id)
  }, [])
  const to = tunisDay(new Date(now).toISOString())
  const from = tunisDay(new Date(now - (rangeDays[range] - 1) * 86_400_000).toISOString())
  // shortcut: the first 200 rounds of the period are listed (the totals count them all); page the list when players need more.
  const { data } = useGameRounds({ type: filterKinds[filter], from, to })
  const shown = (data?.items ?? []).map((r) => ({ ...r, stake: fromMillimes(r.stakeMillimes), win: fromMillimes(r.winMillimes), unpaid: fromMillimes(r.unpaidMillimes) }))
  const ofFilter = (key: Filter) =>
    Object.entries(data?.counts ?? {}).reduce((n, [k, c]) => n + (key === 'all' || filterKinds[key].includes(k as GameKind) ? c : 0), 0)

  const staked = fromMillimes(data?.totals.stakeMillimes ?? 0)
  const won = fromMillimes(data?.totals.winMillimes ?? 0)
  const net = won - staked
  const kind = (r: (typeof shown)[number]) => {
    if (r.cashedOutAt) return t('account.gameHistory.cashedOut', { x: ltr(`${r.cashedOutAt}×`) })
    if (r.crashedAt && r.kind === 'crash') return t('account.gameHistory.crashed', { x: ltr(`${r.crashedAt}×`) })
    return t(`account.gameHistory.kinds.${r.kind}`)
  }
  const netLook = (value: number) => (value > 0 ? 'text-green-400' : '')

  return (
    <>
      <PlayerTitle
        title={t('account.nav.gameHistory')}
        intro={
          // The phone design has no intro, and puts the totals above the filters (order-1 below).
          <span className="max-md:hidden">
            <Trans
              i18nKey="account.gameHistory.intro"
              components={{ bets: <Link to="/my-bets" className="font-bold text-brand-light hover:underline" /> }}
            />
          </span>
        }
      />

      <div className="flex flex-wrap items-center gap-2.5 max-md:order-1">
        <ChipGroup
          scroll
          tone="phoneBrand"
          label={t('account.gameHistory.type')}
          value={filter}
          onChange={(key) => setFilter(key as Filter)}
          className="max-w-full"
          options={[
            { value: 'all', label: `${t('player.sports.all')} ${ofFilter('all')}` },
            { value: 'slots', label: `${t('player.casino.categories.slots')} ${ofFilter('slots')}` },
            { value: 'crash', label: `${t('player.casino.categories.crash')} ${ofFilter('crash')}` },
            { value: 'table', label: `${t('account.gameHistory.kinds.table')} ${ofFilter('table')}` },
            { value: 'live', label: `${t('common.nav.liveCasino')} ${ofFilter('live')}` },
          ]}
        />
        <label className="ms-auto flex items-center gap-2 text-sm text-zinc-400 max-md:hidden">
          {t('account.period')}
          <select value={range} onChange={(event) => setRange(event.target.value as Range)} className="h-10 cursor-pointer rounded-[10px] border border-zinc-700 bg-surface px-3 text-15 text-zinc-100">
            <option value="today">{t('player.match.today')}</option>
            <option value="last7">{t('player.myBets.dates.last7')}</option>
            <option value="last30">{t('player.myBets.dates.last30')}</option>
          </select>
        </label>
      </div>

      <dl className="grid grid-cols-3 gap-2 md:grid-cols-[repeat(auto-fit,minmax(160px,1fr))] md:gap-3">
        {[
          { label: t('account.gameHistory.rounds'), value: f.count(data?.totals.rounds ?? 0), wide: true },
          { label: t('account.gameHistory.staked'), value: f.amount(staked, { cents: true }) },
          { label: t('account.gameHistory.won'), value: f.amount(won, { cents: true }), look: 'max-md:text-green-400' },
        ].map((tile) => (
          <div key={tile.label} className={cn('flex min-w-0 flex-col gap-1 rounded-xl border border-zinc-800 bg-surface p-2.5 md:rounded-2xl md:px-[18px] md:py-4', tile.wide && 'max-md:hidden')}>
            <dt className="text-10 font-extrabold uppercase tracking-[1.1px] text-zinc-400 md:text-xs md:tracking-[1.4px]">{tile.label}</dt>
            <dd className={cn('font-extrabold tabular-nums md:font-display md:text-34 md:font-black md:leading-none', tile.look)}>
              {tile.value}
              {!tile.wide && <span className="max-md:hidden"> {t('common.tnd')}</span>}
            </dd>
          </div>
        ))}
        <div className="flex min-w-0 flex-col gap-1 rounded-xl border border-zinc-800 bg-surface p-2.5 md:rounded-2xl md:border-0 md:bg-zinc-100 md:px-[18px] md:py-4 md:text-ground">
          <dt className="text-10 font-extrabold uppercase tracking-[1.1px] text-zinc-400 md:text-xs md:tracking-[1.4px] md:text-zinc-700">{t('account.gameHistory.net')}</dt>
          <dd className={cn('font-extrabold tabular-nums md:font-display md:text-34 md:font-black md:leading-none', net < 0 && 'max-md:text-brand-light')}>
            {f.amount(net, { cents: true, signed: true })}
            <span className="max-md:hidden"> {t('common.tnd')}</span>
          </dd>
        </div>
      </dl>

      <Card className="overflow-x-auto max-md:hidden">
        <table className="data-table min-w-[760px]">
          <thead>
            <tr>
              <th scope="col">{t('account.cols.time')}</th>
              <th scope="col">{t('account.cols.game')}</th>
              <th scope="col">{t('account.cols.round')}</th>
              <th scope="col" className="text-end">
                {t('account.cols.stake')}
              </th>
              <th scope="col" className="text-end">
                {t('account.cols.win')}
              </th>
              <th scope="col" className="text-end">
                {t('account.cols.net')}
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.map((r) => (
              <tr key={r.round}>
                <td className="text-zinc-300">{f.time(r.at)}</td>
                <td>
                  <span className="block font-bold">{r.game}</span>
                  <span className="text-13 text-zinc-400">{kind(r)}</span>
                </td>
                <td className="text-zinc-400">{r.round}</td>
                <td className="text-end">{f.amount(r.stake, { cents: true })}</td>
                <td className="text-end">
                  {f.amount(r.win, { cents: true })}
                  {r.unpaid > 0 && (
                    <span className="block text-xs text-amber-300">{t('player.wallet.overMonthlyMax', { amount: f.money(r.unpaid, { cents: true }) })}</span>
                  )}
                </td>
                <td className={cn('text-end font-extrabold', netLook(r.win - r.stake))}>{f.amount(r.win - r.stake, { cents: true, signed: true })}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card className="overflow-hidden max-md:order-1 md:hidden">
        <h2 className="bg-surface-2 px-3.5 py-2 text-xs font-extrabold uppercase tracking-[1.1px] text-zinc-400">
          {t('account.gameHistory.todayHeading', { date: f.dayMonth(new Date(now).toISOString()) })}
        </h2>
        <ul>
          {shown.map((r) => (
            <li key={r.round} className="flex items-center gap-3 border-t border-line px-3.5 py-2.5">
              <span className="w-11 shrink-0 text-13 font-bold tabular-nums text-zinc-400">{f.time(r.at)}</span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-sm font-bold">{r.game}</span>
                <span className="truncate text-xs text-zinc-400">
                  {kind(r)} · {t('account.gameHistory.stakeOf', { amount: f.amount(r.stake, { cents: true }) })}
                </span>
                {r.unpaid > 0 && (
                  <span className="text-xs text-amber-300">{t('player.wallet.overMonthlyMax', { amount: f.money(r.unpaid, { cents: true }) })}</span>
                )}
              </span>
              <span className={cn('text-15 font-extrabold tabular-nums', netLook(r.win - r.stake))}>{f.amount(r.win - r.stake, { cents: true, signed: true })}</span>
            </li>
          ))}
        </ul>
      </Card>

      {shown.length === 0 && <p className="text-center text-15 text-zinc-400 max-md:order-1">{t('account.nothing')}</p>}
      <p className="text-sm text-zinc-400 max-md:order-1">{t('account.gameHistory.footnote')}</p>
    </>
  )
}
