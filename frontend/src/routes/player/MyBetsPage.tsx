import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSession } from '@/features/auth/session'
import { knownSport, marketName, matchState, pickName, useCashOut, useMyBets, type MarketEvent, type MatchState, type MyBet, type PriceEvent } from '@/features/betting/api'
import { useBetSlip } from '@/features/betting/slip'
import { useFormat } from '@/i18n/useFormat'
import { errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { useStreamEvent, useStreamTopics } from '@/shared/api/useStream'
import { BRAND } from '@/shared/config'
import { cn } from '@/shared/lib/cn'
import { inPeriod, nowIso, type Period } from '@/shared/lib/period'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { Segmented, Toggle } from '@/shared/ui/Choice'
import { Confirm } from '@/shared/ui/Confirm'
import { SelectField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { Tag } from '@/shared/ui/Tag'
import type { SportKey } from './data'
import { StayInControl } from './StayInControl'

type Leg = { pick: string; market: string; event: string; odds: number; state: MatchState; status: string; sport?: SportKey }
type Outcome = 'won' | 'lost' | 'void' | 'cashedOut'
/** `settled` holds how the bet ended and what it paid back; an open bet may have a cash-out offer instead. */
type Bet = { kind: 'treble' | 'double' | 'single' | 'multiple'; ref: string; placed: string; stake: number; potentialReturn: number; cashOut?: number; cashOutMillimes?: number; settled?: { outcome: Outcome; returned: number; unpaid: number }; legs: Leg[] }

const stateDot: Record<MatchState, string> = {
  live: 'size-[22px] bg-brand shadow-[0_0_0_4px_rgba(217,31,38,0.22)] lg:size-[26px]',
  finished: 'size-[22px] bg-green-500 text-[#052e14] lg:size-[26px]',
  notStarted: 'mx-0.5 size-[18px] border-2 border-zinc-600 lg:size-[22px]',
}
const stateTag: Record<MatchState, string> = {
  live: 'bg-brand-tint text-brand-light',
  finished: 'bg-success-tint text-green-400',
  notStarted: 'bg-line text-zinc-200',
}
// Phones show the status as a coloured line under the match instead of a tag.
const stateText: Record<MatchState, string> = { live: 'text-brand-light', finished: 'text-green-400', notStarted: 'text-white' }
const outcomeTone = { won: 'success', lost: 'muted', void: 'muted', cashedOut: 'light' } as const
const kinds = ['single', 'double', 'treble'] as const

type Status = 'open' | 'settled' | 'all'
type DateFilter = Extract<Period, 'last7' | 'today' | 'last30'>

// Price moves come in bursts: the open bets' cash-out values reload once a burst has passed.
const RELOAD_AFTER_MS = 500

/** Open and settled bets with their selections (live / finished / not started), cash out, filters and bet settings. */
export default function MyBetsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const slip = useBetSlip()
  const queryClient = useQueryClient()
  const { data: session } = useSession()
  const list = useMyBets(session?.role === 'player')
  const cashOut = useCashOut()
  const [status, setStatus] = useState<Status>('open')
  const [date, setDate] = useState<DateFilter>('last7')
  const [sport, setSport] = useState<SportKey | ''>('')

  const api = list.data?.pages.flatMap((page) => page.bets) ?? []
  // An open bet's value moves with its legs' prices: follow their events, and reload the list when one of their markets moves.
  const open = api.filter((b) => b.status === 'open')
  const following = open.flatMap((b) => b.selections.filter((s) => !s.result && s.event.status !== 'finished'))
  useStreamTopics(following.map((s) => `event:${s.event.id}`))
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const moved = (e: PriceEvent | MarketEvent) => {
    if (!following.some((s) => s.market.id === e.marketId)) return
    clearTimeout(timer.current)
    timer.current = setTimeout(() => void queryClient.invalidateQueries({ queryKey: ['bets'] }), RELOAD_AFTER_MS)
  }
  useStreamEvent<PriceEvent>('price', moved)
  useStreamEvent<MarketEvent>('market', moved)

  const leg = (s: MyBet['selections'][number]): Leg => {
    const state = matchState(s.event.status)
    const score = s.event.score && `${s.event.score.home}-${s.event.score.away}`
    return {
      pick: pickName(t, s.name, s.event),
      market: marketName(t, s.market),
      event: `${s.event.home} v ${s.event.away}`,
      odds: s.oddsCenti / 100,
      state,
      sport: knownSport(s.event.sport),
      status:
        state === 'finished'
          ? t('player.myBets.finishedScore', { score: score ?? '' })
          : state === 'live'
            ? [t('player.myBets.states.live'), score].filter(Boolean).join(' · ')
            : f.dateTime(s.event.startTime),
    }
  }
  const bets = api.map(
    (b): Bet => ({
      kind: b.mode === 'single' ? 'single' : (kinds[b.selections.length - 1] ?? 'multiple'),
      ref: b.ref,
      placed: b.placedAt,
      stake: fromMillimes(b.stakeMillimes),
      potentialReturn: fromMillimes(b.potentialReturnMillimes),
      cashOut: b.cashOutMillimes === undefined ? undefined : fromMillimes(b.cashOutMillimes),
      cashOutMillimes: b.cashOutMillimes,
      settled: b.status === 'open' ? undefined : { outcome: b.status === 'cashed_out' ? 'cashedOut' : b.status, returned: fromMillimes(b.paidMillimes), unpaid: fromMillimes(b.unpaidMillimes) },
      legs: b.selections.map(leg),
    }),
  )
  const now = nowIso()
  const filtered = bets.filter((bet) => inPeriod(bet.placed, date, now) && (!sport || bet.legs.some((l) => l.sport === sport)))
  const byStatus = (s: Status) => filtered.filter((bet) => s === 'all' || (s === 'settled') === Boolean(bet.settled))
  const shown = byStatus(status)

  const count = (n: number) => (
    <span className="flex size-[22px] items-center justify-center rounded-full bg-zinc-700 text-13 font-extrabold text-white [label:has(:checked)_&]:bg-white [label:has(:checked)_&]:text-brand">{n}</span>
  )

  return (
    <div className="grid w-full items-start gap-[22px] px-4 pb-14 pt-4 sm:px-6 lg:grid-cols-[minmax(0,1fr)_320px] lg:pt-8 2xl:px-10">
      <div className="flex min-w-0 flex-col gap-[18px]">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="font-display text-46 font-black uppercase leading-[0.9] lg:text-68">{t('player.shell.myBets')}</h1>
          <Segmented
            label={t('player.myBets.status')}
            value={status}
            onChange={(value) => setStatus(value as Status)}
            className="max-sm:w-full"
            options={[
              { value: 'open', label: <span className="flex items-center gap-2">{t('player.myBets.open')}{count(byStatus('open').length)}</span> },
              { value: 'settled', label: <span className="flex items-center gap-2">{t('player.myBets.settled')}{count(byStatus('settled').length)}</span> },
              { value: 'all', label: <span className="flex items-center gap-2">{t('player.sports.all')}{count(byStatus('all').length)}</span> },
            ]}
          />
        </div>

        {shown.length === 0 && (
          <Card className="flex flex-col items-center gap-3 px-5 py-10 text-center">
            <p className="text-15 text-zinc-400">{t('player.myBets.none')}</p>
            <Link to="/sports" className={buttonClass({ variant: 'outline' })}>
              {t('common.nav.sports')}
            </Link>
          </Card>
        )}

        {shown.map((bet, bi) => {
          const odds = bet.legs.reduce((product, leg) => product * leg.odds, 1)
          return (
            <Card key={bet.ref} aria-labelledby={bet.ref} className="overflow-hidden">
              <div className="flex flex-wrap items-center gap-3 border-b border-line px-4 py-4 lg:px-5">
                <h2 id={bet.ref} className="font-display text-26 font-black uppercase leading-none lg:text-32">
                  {t(`player.myBets.kinds.${bet.kind}`)}
                </h2>
                {bet.settled ? (
                  <Tag tone={outcomeTone[bet.settled.outcome]} small>
                    {t(`player.myBets.outcomes.${bet.settled.outcome}`)}
                  </Tag>
                ) : (
                  <Tag tone="danger" small>
                    {t('player.myBets.open')}
                  </Tag>
                )}
                <span className="ms-auto text-13 text-zinc-400 lg:text-sm">
                  {f.dateTime(bet.placed)}
                  <span className="max-sm:hidden"> · {bet.ref}</span>
                </span>
              </div>
              <details open={bi === 0} className="group border-b border-line">
                <summary className="flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 px-4 py-2 text-15 font-bold lg:px-5 [&::-webkit-details-marker]:hidden">
                  <span className="flex min-w-0 flex-col">
                    <span className="text-base sm:hidden">{bet.legs.map((leg) => leg.pick).join(' · ')}</span>
                    <span className="group-open:hidden max-sm:text-sm max-sm:font-normal max-sm:text-zinc-400">{t('player.myBets.show', { n: bet.legs.length })}</span>
                    <span className="hidden group-open:inline max-sm:text-sm max-sm:font-normal max-sm:text-zinc-400">{t('player.myBets.hide', { n: bet.legs.length })}</span>
                  </span>
                  <Icon name="chevronDown" size={18} className="shrink-0 transition-transform group-open:rotate-180" />
                </summary>
                <ul>
                  {bet.legs.map((leg) => (
                    <li key={`${leg.event}|${leg.market}`} className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-line px-4 py-3.5 lg:px-5">
                      <span role="img" aria-label={t(`player.myBets.states.${leg.state}`)} className={cn('flex shrink-0 items-center justify-center rounded-full', stateDot[leg.state])}>
                        {leg.state === 'finished' && <Icon name="check" size={14} />}
                      </span>
                      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <span className="text-base font-bold lg:text-17">{leg.pick}</span>
                        <span className="text-13 text-zinc-400 lg:text-sm">
                          <span className="max-sm:hidden">{leg.market} · </span>
                          {leg.event}
                        </span>
                        <span className={cn('text-13 font-bold sm:hidden', stateText[leg.state])}>{leg.status}</span>
                      </span>
                      <span className={cn('rounded-md px-2 py-1 text-xs font-extrabold uppercase max-sm:hidden lg:text-13', stateTag[leg.state])}>{leg.status}</span>
                      <span className="w-[52px] text-end text-lg font-extrabold tabular-nums">{f.amount(leg.odds, { digits: 2 })}</span>
                    </li>
                  ))}
                </ul>
              </details>
              <div className="flex flex-col gap-4 px-4 pb-5 pt-4 lg:px-5">
                {/* Phones merge stake and odds into one item so the potential return fits on the same row. */}
                <dl className="flex flex-wrap items-end gap-4 max-sm:flex-nowrap">
                  <div className="flex min-w-0 flex-[1_1_120px] flex-col gap-1 max-sm:flex-none">
                    <dt className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400">
                      {t('player.bet.stake')}
                      <span className="sm:hidden"> · {t('player.myBets.odds')}</span>
                    </dt>
                    <dd className="whitespace-nowrap text-lg font-extrabold tabular-nums">
                      {f.money(bet.stake, { cents: true })}
                      <span className="sm:hidden"> · {f.amount(odds, { digits: 2 })}</span>
                    </dd>
                  </div>
                  <div className="flex flex-[1_1_120px] flex-col gap-1 max-sm:hidden">
                    <dt className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400">{t('player.myBets.odds')}</dt>
                    <dd className="text-lg font-extrabold tabular-nums">{f.amount(odds, { digits: 2 })}</dd>
                  </div>
                  <div className="flex min-w-0 flex-[1_1_200px] flex-col items-end gap-0.5">
                    <dt className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400">
                      {bet.settled ? t('player.myBets.returned') : t('player.bet.potentialReturn')}
                    </dt>
                    <dd className="font-display text-30 font-black leading-none tabular-nums lg:text-4xl">
                      {f.money(bet.settled ? bet.settled.returned : bet.potentialReturn, { cents: true })}
                    </dd>
                    {bet.settled && bet.settled.unpaid > 0 && (
                      <dd className="text-13 text-amber-300">{t('player.wallet.overMonthlyMax', { amount: f.money(bet.settled.unpaid, { cents: true }) })}</dd>
                    )}
                  </div>
                </dl>
                {!bet.settled && bet.cashOut !== undefined && (
                  <Confirm
                    title={t('player.myBets.cashOutTitle')}
                    body={t('player.myBets.cashOutBody', { amount: f.money(bet.cashOut, { cents: true }) })}
                    confirm={t('player.myBets.cashOut', { amount: f.money(bet.cashOut, { cents: true }) })}
                    dismiss={t('player.myBets.keepBet')}
                    disabled={cashOut.isPending}
                    onConfirm={() => cashOut.mutate({ ref: bet.ref, expectedMillimes: bet.cashOutMillimes ?? 0 })}
                    className={buttonClass({ variant: 'secondary', size: 'xl' })}
                  >
                    <Icon name="download" size={20} />
                    {t('player.myBets.cashOut', { amount: f.money(bet.cashOut, { cents: true }) })}
                  </Confirm>
                )}
                {/* A refused cash-out says why; a PRICE_CHANGED has already put the value now on the button. */}
                {cashOut.isError && cashOut.variables.ref === bet.ref && (
                  <p role="alert" className="text-sm font-semibold text-brand-light">
                    {t(errorKey(cashOut.error), { brand: BRAND })}
                  </p>
                )}
              </div>
            </Card>
          )
        })}
        {list.hasNextPage && (
          <Button variant="outline" onClick={() => void list.fetchNextPage()} disabled={list.isFetchingNextPage} className="self-center">
            {t('player.myBets.more')}
          </Button>
        )}
      </div>

      <aside className="flex min-w-0 flex-col gap-[18px] lg:pt-[86px]">
        <Card aria-labelledby="bet-filter" className="flex flex-col gap-3.5 p-5">
          <h2 id="bet-filter" className="font-display text-28 font-black uppercase leading-none">
            {t('player.myBets.filter')}
          </h2>
          <SelectField label={t('player.myBets.date')} value={date} onChange={(event) => setDate(event.target.value as DateFilter)}>
            <option value="last7">{t('player.myBets.dates.last7')}</option>
            <option value="today">{t('player.match.today')}</option>
            <option value="last30">{t('player.myBets.dates.last30')}</option>
          </SelectField>
          <SelectField label={t('player.sports.pickSport')} value={sport} onChange={(event) => setSport(event.target.value as SportKey | '')}>
            <option value="">{t('player.myBets.allSports')}</option>
            <option value="football">{t('player.sportNames.football')}</option>
            <option value="basketball">{t('player.sportNames.basketball')}</option>
            <option value="tennis">{t('player.sportNames.tennis')}</option>
          </SelectField>
          <div className="flex flex-col gap-2.5 border-t border-zinc-800 pt-3.5">
            <span className="text-xs font-extrabold uppercase tracking-[1.4px] text-zinc-400">{t('player.myBets.selectionStatus')}</span>
            {(['live', 'finished', 'notStarted'] as const).map((state) => (
              <span key={state} className="flex items-center gap-2.5 text-15">
                <span aria-hidden="true" className={cn('rounded-full', state === 'live' ? 'size-3.5 bg-brand' : state === 'finished' ? 'size-3.5 bg-green-500' : 'mx-0.5 size-2.5 border-2 border-zinc-600')} />
                {t(`player.myBets.states.${state}`)}
              </span>
            ))}
          </div>
        </Card>
        <Card aria-labelledby="bet-settings" className="flex flex-col gap-3 p-5">
          <h2 id="bet-settings" className="font-display text-28 font-black uppercase leading-none">
            {t('player.myBets.settings')}
          </h2>
          <Toggle label={t('player.bet.acceptChanges')} description={t('player.myBets.acceptHelp')} checked={slip.acceptHigher} onChange={slip.setAcceptHigher} />
        </Card>
      </aside>
      <StayInControl className="lg:col-span-2" />
    </div>
  )
}
