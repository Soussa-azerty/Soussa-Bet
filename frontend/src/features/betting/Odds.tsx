import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFormat } from '@/i18n/useFormat'
import { useStreamTopics } from '@/shared/api/useStream'
import { cn } from '@/shared/lib/cn'
import { Icon } from '@/shared/ui/Icon'
import { press } from '@/shared/ui/styles'
import { StatusDot } from '@/shared/ui/Tag'
import { knownSport, marketName, matchState, pickName, useEvent, type SportEvent, type SportMarket } from './api'
import { useBetSlip } from './slip'

const stateDot = { live: 'live', notStarted: 'off', finished: 'on' } as const
const clockLook = { live: 'text-brand-light', notStarted: 'text-zinc-200', finished: 'text-green-400' }

type Outcome = SportMarket['outcomes'][number]

const missing = (className?: string) => (
  <span aria-hidden="true" className={cn('flex h-11 items-center justify-center rounded-[9px] border border-dashed border-zinc-800 text-zinc-600', className)}>
    –
  </span>
)

/**
 * One price: a checkbox drawn as a button that adds the outcome to the bet slip and stays lit while it's there. `label` is
 * the short text on the button ("1", "X"). No outcome is a market that doesn't exist (no draw in tennis); an outcome
 * without a price shows a dash, and one whose market is closed can't be picked.
 */
export function OddsButton({ label, outcome, market, event, className }: { label: string; outcome?: Outcome; market: SportMarket; event: SportEvent; className?: string }) {
  const { t } = useTranslation()
  const f = useFormat()
  const slip = useBetSlip()
  const oddsCenti = outcome?.oddsCenti
  const priceVersion = outcome?.version
  if (!outcome || oddsCenti === undefined || priceVersion === undefined) return missing(className)
  const price = f.amount(oddsCenti / 100, { digits: 2 })
  const pick = pickName(t, outcome.name, event)
  return (
    <label className={cn('min-w-0 cursor-pointer has-disabled:cursor-not-allowed', className)}>
      <input
        type="checkbox"
        checked={slip.isPicked(outcome.id)}
        disabled={!outcome.open}
        onChange={() =>
          slip.toggle({
            outcomeId: outcome.id,
            eventId: event.id,
            oddsCenti,
            priceVersion,
            pick,
            market: marketName(t, market),
            event: `${event.home} v ${event.away}`,
            live: event.status === 'live',
            sport: event.sport,
          })
        }
        aria-label={t('player.bet.pickAt', { pick, odds: price })}
        className="peer sr-only"
      />
      <span
        className={cn(
          'flex rounded-[9px] border border-zinc-800 bg-surface-2 text-white hover:border-zinc-600 active:bg-zinc-700',
          press,
          'h-11 items-center justify-between gap-2 px-2.5',
          'peer-checked:border-brand peer-checked:bg-brand peer-disabled:opacity-40',
          'peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand-light',
        )}
      >
        <span className="line-clamp-2 text-xs leading-tight font-bold opacity-75">{label}</span>
        <span className="text-15 font-extrabold tabular-nums">{price}</span>
      </span>
    </label>
  )
}

/**
 * An event: stacks on phones (teams, then prices), one line on wide screens, with its main market's prices (1 · X · 2,
 * or 1 · 2), which follow the stream. The "+N" button opens the event's other markets under the row (`defaultOpen`
 * starts it open).
 */
export function MatchRow({ event: e, defaultOpen = false }: { event: SportEvent; defaultOpen?: boolean }) {
  const { t } = useTranslation()
  const f = useFormat()
  const [open, setOpen] = useState(defaultOpen)
  useStreamTopics([`event:${e.id}`])
  const state = matchState(e.status)
  const sport = knownSport(e.sport)
  const clock = state === 'live' ? t('player.match.live') : state === 'finished' ? t('player.match.ft') : f.time(e.startTime)
  const clockNote = state === 'notStarted' ? f.dayMonth(e.startTime) : sport && t(`player.sportNames.${sport}`)
  const league = [e.competition.category, e.competition.name].filter(Boolean).join(' · ')
  const main = e.main
  const outcome = (name: string) => main?.outcomes.find((o) => o.name === name)
  const columns: Array<[string, Outcome | undefined]> = [
    ['1', outcome('1')],
    ['X', main?.type === '1x2' ? outcome('X') : undefined],
    ['2', outcome('2')],
  ]
  const more = e.openMarkets - (main ? 1 : 0)

  return (
    <li className="border-t border-line">
      <div className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 gap-y-2.5 px-3.5 py-3 md:grid-cols-[84px_minmax(0,1fr)_auto_minmax(0,300px)_64px] md:gap-x-4 md:px-5">
        <span className="flex items-center gap-2 max-md:order-3 md:flex-col md:items-start md:gap-1">
          <span className="flex items-center gap-2">
            <StatusDot tone={stateDot[state]} />
            <span className={cn('text-13 font-extrabold tabular-nums', clockLook[state])}>{clock}</span>
          </span>
          {clockNote && <span className="text-11 font-bold uppercase tracking-[1px] text-zinc-400 max-md:hidden">{clockNote}</span>}
        </span>
        <span className="flex min-w-0 flex-col gap-0.5 max-md:order-1">
          {league && <span className="truncate text-xs text-zinc-400">{league}</span>}
          <span className="truncate text-15 font-bold">{e.home}</span>
          <span className="truncate text-15 font-bold">{e.away}</span>
        </span>
        <span className="flex flex-col items-end font-display text-xl font-black leading-[1.05] tabular-nums max-md:order-2">
          {e.score && (
            <>
              <span>{e.score.home}</span>
              <span>{e.score.away}</span>
            </>
          )}
        </span>
        {main ? (
          <span className="col-span-full grid grid-cols-3 gap-1.5 max-md:order-4 md:col-span-1">
            {columns.map(([label, o]) => (
              <OddsButton key={label} label={label} outcome={o} market={main} event={e} />
            ))}
          </span>
        ) : (
          <span className="col-span-full max-md:order-4 md:col-span-1" />
        )}
        {more > 0 ? (
          <button
            type="button"
            aria-label={t('player.bet.moreMarkets', { n: more })}
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            className={cn(
              'flex h-11 items-center justify-center gap-1 rounded-[9px] text-13 font-extrabold tabular-nums max-md:hidden',
              open ? 'bg-zinc-100 text-ground' : 'border border-zinc-800 hover:bg-surface-2',
            )}
          >
            +{more}
            <Icon name={open ? 'chevronUp' : 'chevronDown'} size={14} />
          </button>
        ) : (
          <span className="max-md:hidden" />
        )}
      </div>
      {open && <MoreMarkets event={e} />}
    </li>
  )
}

/** The event's other markets, from GET /api/events/{id}; their prices follow the stream too. */
function MoreMarkets({ event }: { event: SportEvent }) {
  const { t } = useTranslation()
  const { data } = useEvent(event.id, true)
  const markets = (data?.markets ?? []).filter((m) => m.id !== event.main?.id)

  return (
    <div className="grid gap-3 px-3.5 pb-4 sm:grid-cols-2 md:px-5">
      {markets.map((market) => (
        <fieldset key={market.id} className="flex flex-col gap-2.5 rounded-[14px] border border-zinc-800 bg-ground p-3.5">
          <legend className="float-start mb-0.5 text-xs font-extrabold uppercase tracking-[1.3px] text-zinc-300">{marketName(t, market)}</legend>
          <span className="grid gap-1.5" style={{ gridTemplateColumns: `repeat(${market.outcomes.length}, minmax(0, 1fr))` }}>
            {market.outcomes.map((o) => (
              <OddsButton key={o.id} label={pickName(t, o.name, event)} outcome={o} market={market} event={event} />
            ))}
          </span>
        </fieldset>
      ))}
    </div>
  )
}
