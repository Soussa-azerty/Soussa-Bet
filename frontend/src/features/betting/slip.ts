import { createContext, useContext, useState } from 'react'
import { useFormat } from '@/i18n/useFormat'
import { ApiError, errorKey } from '@/shared/api/client'
import { toMillimes } from '@/shared/api/money'
import { useStreamEvent, useStreamTopics } from '@/shared/api/useStream'
import { amountError } from '@/shared/lib/amount'
import { usePlaceBets, type PriceEvent } from './api'

/**
 * One price in the slip, as the player saw it: the outcome and its price version (what a bet sends), and the words shown.
 * A slip holds one pick per event, so picking another outcome of `eventId` replaces it. `changed` marks a price that moved
 * since it was picked; the next Place bet sends the new one.
 */
export type Selection = {
  outcomeId: number
  eventId: number
  oddsCenti: number
  priceVersion: number
  pick: string
  market: string
  event: string
  live?: boolean
  sport?: string
  changed?: boolean
}

export type SlipMode = 'singles' | 'multiple'

type Price = { outcomeId: number; oddsCenti: number; priceVersion: number }

const decimal = (s: Selection) => s.oddsCenti / 100
const product = (selections: Selection[]) => selections.reduce((total, s) => total * decimal(s), 1)

/** What the slip adds up to (shown only: the server works out the return): one multiple of every pick, or a single per pick with the same stake each. */
export function slipTotals(selections: Selection[], stake: number, mode: SlipMode) {
  const multiple = mode === 'multiple' && selections.length > 1
  const each = Number.isFinite(stake) ? stake : 0
  return multiple
    ? { multiple, totalStake: each, totalOdds: product(selections), potentialReturn: each * product(selections) }
    : { multiple, totalStake: each * selections.length, totalOdds: product(selections), potentialReturn: selections.reduce((sum, s) => sum + each * decimal(s), 0) }
}

/** Adds a pick, takes it out if it's already there, or swaps it for the event's other pick. */
export function togglePick(selections: Selection[], pick: Selection) {
  if (selections.some((s) => s.outcomeId === pick.outcomeId)) return selections.filter((s) => s.outcomeId !== pick.outcomeId)
  return [...selections.filter((s) => s.eventId !== pick.eventId), pick]
}

/** The slip at newer prices (from the stream, or a PRICE_CHANGED): an older or repeated version changes nothing; new odds mark the pick changed. */
export function reprice(selections: Selection[], prices: Price[]) {
  return selections.map((s) => {
    const p = prices.find((price) => price.outcomeId === s.outcomeId)
    if (!p || p.priceVersion <= s.priceVersion) return s
    return { ...s, oddsCenti: p.oddsCenti, priceVersion: p.priceVersion, changed: s.changed || p.oddsCenti !== s.oddsCenti }
  })
}

type SlipError = NonNullable<ReturnType<typeof amountError>> | ReturnType<typeof errorKey>

/** The slip every page under PlayerLayout shares. It follows its picks' events on the stream, and places through POST /api/bets. */
export function useSlipState() {
  const f = useFormat()
  const placing = usePlaceBets()
  const [selections, setSelections] = useState<Selection[]>([])
  const [stakeText, setStakeText] = useState('20')
  const [mode, setMode] = useState<SlipMode>('multiple')
  const [acceptHigher, setAcceptHigher] = useState(true)
  const [justPlaced, setJustPlaced] = useState<string[]>([])
  const [error, setError] = useState<SlipError | null>(null)
  // One Idempotency-Key per slip asked for, kept when Place bet is pressed again after a lost answer (the bet may have
  // been placed); a new one once the player changes the slip or a slip was placed. New prices from the stream or a
  // refusal keep it: a refused try left the key unused, and a placed one makes the retry IDEMPOTENCY_MISMATCH, not a
  // second bet.
  const [key, setKey] = useState(() => crypto.randomUUID())

  useStreamTopics(selections.map((s) => `event:${s.eventId}`))
  useStreamEvent<PriceEvent>('price', (e) => setSelections((current) => reprice(current, [{ outcomeId: e.outcomeId, oddsCenti: e.oddsCenti, priceVersion: e.version }])))

  const stake = f.parse(stakeText)
  const totals = slipTotals(selections, stake, mode)
  // Any change to the slip clears the last result, so a stale "placed" or error never sits over new picks.
  const edit =
    <A extends unknown[]>(apply: (...args: A) => void) =>
    (...args: A) => {
      setJustPlaced([])
      setError(null)
      setKey(crypto.randomUUID())
      apply(...args)
    }

  return {
    selections,
    stakeText,
    stake,
    mode,
    totals,
    justPlaced,
    error,
    acceptHigher,
    setAcceptHigher: edit(setAcceptHigher),
    placing: placing.isPending,
    live: selections.some((s) => s.live),
    isPicked: (outcomeId: number) => selections.some((s) => s.outcomeId === outcomeId),
    toggle: edit((pick: Selection) => setSelections((current) => togglePick(current, pick))),
    remove: edit((outcomeId: number) => setSelections((current) => current.filter((s) => s.outcomeId !== outcomeId))),
    clear: edit(() => setSelections([])),
    setStake: edit(setStakeText),
    // Written back in the reader's format and rounded to millimes, so "+10" never leaves float noise to be misread.
    addStake: edit((n: number) => {
      const next = (Number.isFinite(stake) ? stake : 0) + n
      setStakeText(f.amount(next, { cents: !Number.isInteger(next) }))
    }),
    setMode: edit(setMode),
    place: () => {
      const problem = amountError(stake)
      if (problem) {
        setError(problem)
        return
      }
      setError(null)
      setJustPlaced([])
      placing.mutate(
        {
          key,
          mode: totals.multiple ? 'multiple' : 'singles',
          stakeMillimes: toMillimes(stake),
          acceptHigherOdds: acceptHigher,
          selections: selections.map(({ outcomeId, oddsCenti, priceVersion }) => ({ outcomeId, oddsCenti, priceVersion })),
        },
        {
          onSuccess: ({ bets }) => {
            setJustPlaced(bets.map((bet) => bet.ref))
            setSelections([])
            setKey(crypto.randomUUID())
          },
          onError: (failure) => {
            // The new prices come back with the refusal: the slip takes them, and the next Place bet sends them.
            if (failure instanceof ApiError && failure.code === 'PRICE_CHANGED')
              setSelections((current) => reprice(current, (failure.details as { prices?: Price[] } | undefined)?.prices ?? []))
            setError(errorKey(failure))
          },
        },
      )
    },
  }
}

type Slip = ReturnType<typeof useSlipState>

export const SlipContext = createContext<Slip | null>(null)

export function useBetSlip() {
  const slip = useContext(SlipContext)
  if (!slip) throw new Error('useBetSlip needs a BetSlipProvider (PlayerLayout)')
  return slip
}
