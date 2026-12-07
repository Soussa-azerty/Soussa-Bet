import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { statementCsvUrl, useMe, useMovements, type Movement, type MovementFilter } from '@/features/player/account'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { cn } from '@/shared/lib/cn'
import { periodRange } from '@/shared/lib/period'
import { Alert } from '@/shared/ui/Alert'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { ChipGroup } from '@/shared/ui/Choice'
import { Icon, type IconName } from '@/shared/ui/Icon'
import { Tag, type TagTone } from '@/shared/ui/Tag'

type Kind = Movement['kind']
const kindTone: Record<Kind, TagTone> = { cashTopUp: 'light', cashback: 'success', deposit: 'outline', cashOut: 'sent', withdrawal: 'sent', received: 'success' }
const kindIcon: Record<Kind, IconName> = { cashTopUp: 'store', cashback: 'transfers', deposit: 'plus', cashOut: 'store', withdrawal: 'bank', received: 'transfers' }

type Filter = 'all' | NonNullable<MovementFilter['type']>
const filterKinds: Record<Exclude<Filter, 'all'>, Kind[]> = { deposits: ['deposit'], cash: ['cashTopUp'], withdrawals: ['cashOut', 'withdrawal'], cashback: ['cashback'] }
type Range = 'last7' | 'last30' | 'thisYear'

/**
 * Every deposit, withdrawal, cash top-up, cash-out code and cashback, from the API (Tunis days). A skipped cashback
 * day shows as "Not paid · withdrawal within 24h", 0.000 (brief §04).
 * shortcut: the first page only (50 rows); a "show more" with the cursor when histories grow longer.
 */
export default function TransfersPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const me = useMe().data
  const [filter, setFilter] = useState<Filter>('all')
  const [range, setRange] = useState<Range>('last7')
  const period = periodRange(range)
  const all = useMovements(period)
  const filtered = useMovements({ ...period, type: filter === 'all' ? undefined : filter })
  const periodRows = (all.data?.rows ?? []).map((r) => ({ ...r, amount: fromMillimes(r.amountMillimes) }))
  const shown = ((filter === 'all' ? all.data : filtered.data)?.rows ?? []).map((r) => ({ ...r, amount: fromMillimes(r.amountMillimes) }))
  const ofFilter = (key: Filter) => periodRows.filter((r) => key === 'all' || filterKinds[key].includes(r.kind))
  const counter = me ? `${me.counter.id} · ${me.counter.name}` : ''

  const detail = (r: Movement) => {
    switch (r.kind) {
      case 'cashTopUp':
        return t('account.transfers.details.atCounter', { counter })
      case 'cashOut':
        return r.ref.startsWith('CC-') && r.status === 'collected' ? t('account.transfers.details.codeCollected', { counter }) : t('account.transfers.details.atCounter', { counter })
      case 'cashback':
        // A skipped day: "Not paid · withdrawal within 24h", 0.000 (spec §5.9).
        if (r.status === 'notPaid') return t('account.transfers.withdrawal24h')
        return t('account.transfers.details.cashbackOf', { date: f.dayMonth(new Date(Date.parse(r.at) - 86_400_000).toISOString()) })
      default:
        return r.ref
    }
  }
  const moneyIn = periodRows.filter((r) => r.amount > 0 && r.kind !== 'cashback').reduce((sum, r) => sum + r.amount, 0)
  const moneyOut = -periodRows.filter((r) => r.amount < 0).reduce((sum, r) => sum + r.amount, 0)
  const cashback = periodRows.filter((r) => r.kind === 'cashback')
  const cashbackPaid = cashback.reduce((sum, r) => sum + r.amount, 0)
  const amountLook = (amount: number) => (amount > 0 ? 'text-green-400' : amount === 0 ? 'text-zinc-400' : '')
  const status = (r: Movement) => <span className="text-zinc-300">{t(`account.transfers.status.${r.status}`)}</span>

  // Phone list is grouped by day, newest first.
  const days = new Map<string, typeof shown>()
  for (const r of shown) days.set(f.dayMonth(r.at), [...(days.get(f.dayMonth(r.at)) ?? []), r])
  const error = all.error ?? filtered.error

  return (
    <>
      <PlayerTitle title={t('account.nav.transfers')} intro={t('account.transfers.intro')}>
        <a href={statementCsvUrl({ ...period, type: filter === 'all' ? undefined : filter })} download className={buttonClass({ variant: 'outline' }, 'max-md:hidden')}>
          <Icon name="download" size={18} />
          {t('account.transfers.statement')}
        </a>
      </PlayerTitle>
      {error && <Alert tone="danger" title={t(errorKey(error))} />}

      {/* Phones show the totals first, wider screens the filters first (as in their designs). */}
      <div className="flex flex-col gap-3.5 lg:gap-[18px]">
        <div className="grid grid-cols-3 gap-2 md:grid-cols-[repeat(auto-fit,minmax(190px,1fr))] md:gap-3">
          {[
            { label: t('account.transfers.moneyIn'), value: moneyIn, caption: t('account.transfers.moneyInCaption'), look: 'text-green-400 md:text-white' },
            { label: t('account.transfers.moneyOut'), value: moneyOut, caption: t('account.transfers.moneyOutCaption'), look: 'text-brand-light md:text-white' },
          ].map((tile) => (
            <div key={tile.label} className="flex min-w-0 flex-col gap-1 rounded-xl border border-zinc-800 bg-surface p-2.5 md:rounded-2xl md:px-[18px] md:py-4">
              <span className="text-10 font-extrabold uppercase tracking-[1.1px] text-zinc-400 md:text-xs md:tracking-[1.4px]">{tile.label}</span>
              <span className={cn('font-extrabold tabular-nums md:font-display md:text-34 md:font-black md:leading-none', tile.look)}>
                {f.amount(tile.value, { cents: true })}
                <span className="max-md:hidden"> {t('common.tnd')}</span>
              </span>
              <span className="text-13 text-zinc-400 max-md:hidden">{tile.caption}</span>
            </div>
          ))}
          <div className="flex min-w-0 flex-col gap-1 rounded-xl border border-zinc-800 bg-surface p-2.5 md:rounded-2xl md:border-0 md:bg-zinc-100 md:px-[18px] md:py-4 md:text-ground">
            <span className="text-10 font-extrabold uppercase tracking-[1.1px] text-zinc-400 md:text-xs md:tracking-[1.4px] md:text-zinc-700">{t('account.transfers.cashbackReceived')}</span>
            <span className="font-extrabold tabular-nums md:font-display md:text-34 md:font-black md:leading-none">
              {f.amount(cashbackPaid, { cents: true })}
              <span className="max-md:hidden"> {t('common.tnd')}</span>
            </span>
            <span className="text-13 text-zinc-700 max-md:hidden">
              {t('account.transfers.daysPaid', { paid: cashback.filter((r) => r.status === 'paid').length, total: cashback.length })}
            </span>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2.5 md:order-first">
          <ChipGroup
            scroll
            label={t('account.transfers.type')}
            value={filter}
            onChange={(key) => setFilter(key as Filter)}
            className="max-w-full"
            options={(['all', 'deposits', 'cash', 'withdrawals', 'cashback'] as const).map((key) => ({
              value: key,
              label: `${key === 'all' ? t('player.sports.all') : t(`account.transfers.filters.${key}`)} ${ofFilter(key).length}`,
            }))}
          />
          <label className="ms-auto flex items-center gap-2 text-sm text-zinc-400 max-md:hidden">
            {t('account.period')}
            <select value={range} onChange={(event) => setRange(event.target.value as Range)} className="h-10 cursor-pointer rounded-[10px] border border-zinc-700 bg-surface px-3 text-15 text-zinc-100">
              <option value="last7">{t('player.myBets.dates.last7')}</option>
              <option value="last30">{t('player.myBets.dates.last30')}</option>
              <option value="thisYear">{t('account.thisYear')}</option>
            </select>
          </label>
        </div>
      </div>

      <Card className="overflow-x-auto max-md:hidden">
        <table className="data-table min-w-[760px]">
          <thead>
            <tr>
              <th scope="col">{t('account.cols.date')}</th>
              <th scope="col">{t('account.cols.type')}</th>
              <th scope="col">{t('account.cols.details')}</th>
              <th scope="col">{t('account.cols.status')}</th>
              <th scope="col" className="text-end">
                {t('account.cols.amount')}
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.map((r) => (
              <tr key={r.ref}>
                <td className="whitespace-nowrap text-zinc-300">{f.dateTime(r.at)}</td>
                <td>
                  <Tag tone={kindTone[r.kind]}>{t(`account.transfers.kinds.${r.kind}`)}</Tag>
                </td>
                <td>
                  <span className="block font-semibold">{detail(r)}</span>
                  <span className="text-13 text-zinc-400">{r.ref}</span>
                </td>
                <td>{status(r)}</td>
                <td className={cn('text-end font-extrabold', amountLook(r.amount))}>{f.amount(r.amount, { cents: true, signed: true })}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>

      <Card className="overflow-hidden md:hidden">
        <ul aria-label={t('account.nav.transfers')}>
          {[...days].map(([day, rows]) => (
            <li key={day}>
              <h2 className="bg-surface-2 px-3.5 py-2 text-xs font-extrabold uppercase tracking-[1.1px] text-zinc-400">{day}</h2>
              <ul>
                {rows.map((r) => (
                  <li key={r.ref} className="flex items-center gap-2.5 border-t border-line px-3.5 py-2.5">
                    <span
                      className={cn(
                        'flex size-[34px] shrink-0 items-center justify-center rounded-[9px]',
                        r.kind === 'cashback' ? (r.amount ? 'bg-brand' : 'bg-line') : r.amount > 0 ? 'bg-success-tint text-green-400' : 'bg-brand-tint text-brand-light',
                      )}
                    >
                      <Icon name={kindIcon[r.kind]} size={18} />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="text-sm font-bold">{t(`account.transfers.kinds.${r.kind}`)}</span>
                      <span className="truncate text-xs text-zinc-400">
                        {detail(r)} · {f.time(r.at)}
                      </span>
                    </span>
                    <span className="flex shrink-0 flex-col items-end">
                      <span className={cn('text-15 font-extrabold tabular-nums', amountLook(r.amount))}>{f.amount(r.amount, { cents: true, signed: true })}</span>
                      <span className={cn('text-11 font-bold', r.status === 'paid' ? 'text-green-400' : 'text-zinc-400')}>{t(`account.transfers.status.${r.status}`)}</span>
                    </span>
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
      </Card>

      {all.isSuccess && shown.length === 0 && <p className="text-center text-15 text-zinc-400">{t('account.nothing')}</p>}
      <p className="text-sm text-zinc-400">{t('account.transfers.footnote')}</p>
    </>
  )
}
