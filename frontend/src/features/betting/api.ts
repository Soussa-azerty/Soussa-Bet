import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type InfiniteData } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { useRef } from 'react'
import type { z } from 'zod'
import { apiRequest } from '@/shared/api/client'
import {
  zCashOutBetResponse,
  zEventDetail,
  zEventList,
  zListBetsResponse,
  zPlaceBetsResponse,
  zSportList,
  type zEventSummary,
  type zMarket,
  type zMyBet,
  type zSelection,
} from '@/shared/api/generated/zod.gen'
import { sportKeys, type SportKey } from '@/routes/player/data'
import { useStreamEvent, useStreamTopics } from '@/shared/api/useStream'

export type SportEvent = z.output<typeof zEventSummary>
export type SportMarket = z.output<typeof zMarket>
export type MyBet = z.output<typeof zMyBet>
type EventList = z.output<typeof zEventList>
type EventDetail = z.output<typeof zEventDetail>
type BetPage = z.output<typeof zListBetsResponse>

/** The stream's price and market events (openapi `/stream`). */
export type PriceEvent = { marketId: number; outcomeId: number; oddsCenti: number; version: number }
export type MarketEvent = { marketId: number; status: 'open' | 'suspended' }

export const useSports = () => useQuery({ queryKey: ['sports'], queryFn: () => apiRequest('/sports', zSportList) })

/** Live or upcoming events, of one sport or all. Live ones reload every 30 s for their scores: the stream carries prices only. */
export const useEvents = (live: boolean, sport?: string) =>
  useQuery({
    queryKey: ['events', 'list', { live, sport }],
    queryFn: () => apiRequest(`/events?${new URLSearchParams({ live: String(live), ...(sport ? { sport } : {}) })}`, zEventList),
    refetchInterval: live ? 30_000 : false,
  })

/** One event with every market (the "+N" markets under a row). */
export const useEvent = (id: number, enabled: boolean) =>
  useQuery({ queryKey: ['events', 'detail', id], queryFn: () => apiRequest(`/events/${id}`, zEventDetail), enabled })

/** The player's bets, newest first, a page at a time. */
export const useMyBets = (enabled: boolean) =>
  useInfiniteQuery({
    queryKey: ['bets'],
    queryFn: ({ pageParam }) => apiRequest(`/bets${pageParam ? `?cursor=${encodeURIComponent(pageParam)}` : ''}`, zListBetsResponse),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor,
    enabled,
  })

type Slip = { mode: 'singles' | 'multiple'; stakeMillimes: number; acceptHigherOdds: boolean; selections: Array<z.output<typeof zSelection>> }

/** Places a slip under `key`, the slip's Idempotency-Key: the same for a retry, a new one once the slip changes. */
export function usePlaceBets() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ key, ...slip }: Slip & { key: string }) => apiRequest('/bets', zPlaceBetsResponse, { method: 'POST', body: slip, idempotencyKey: key }),
    onSuccess: () => Promise.all([queryClient.invalidateQueries({ queryKey: ['bets'] }), queryClient.invalidateQueries({ queryKey: ['wallet'] })]),
  })
}

/**
 * Cashes a bet out at the value the player saw, one Idempotency-Key per bet and value asked for: a retry after a lost
 * answer gets the stored one. A PRICE_CHANGED shows the value now in the list; anything else reloads it.
 */
export function useCashOut() {
  const queryClient = useQueryClient()
  const keys = useRef(new Map<string, string>())
  const keyFor = (ask: string) => keys.current.get(ask) ?? keys.current.set(ask, crypto.randomUUID()).get(ask)!
  return useMutation({
    mutationFn: ({ ref, expectedMillimes }: { ref: string; expectedMillimes: number }) =>
      apiRequest(`/bets/${encodeURIComponent(ref)}/cash-out`, zCashOutBetResponse, {
        method: 'POST',
        body: { expectedMillimes },
        idempotencyKey: keyFor(`${ref} ${expectedMillimes}`),
      }),
    onSuccess: () => Promise.all([queryClient.invalidateQueries({ queryKey: ['bets'] }), queryClient.invalidateQueries({ queryKey: ['wallet'] })]),
    onError: (error, { ref }) => {
      const value = (error as { code?: string; details?: { cashOutMillimes?: number } }).details?.cashOutMillimes
      if ((error as { code?: string }).code !== 'PRICE_CHANGED' || value === undefined) return queryClient.invalidateQueries({ queryKey: ['bets'] })
      queryClient.setQueryData<InfiniteData<BetPage>>(['bets'], (data) =>
        data && { ...data, pages: data.pages.map((page) => ({ ...page, bets: page.bets.map((b) => (b.ref === ref ? { ...b, cashOutMillimes: value } : b)) })) },
      )
    },
  })
}

/** A market with a stream event applied: a newer price for one of its outcomes, or its new status. */
export function patchMarket(market: SportMarket, event: PriceEvent | MarketEvent): SportMarket {
  if (market.id !== event.marketId) return market
  if ('status' in event)
    return { ...market, status: event.status, outcomes: market.outcomes.map((o) => ({ ...o, open: event.status === 'open' && o.oddsCenti !== undefined })) }
  return {
    ...market,
    outcomes: market.outcomes.map((o) =>
      // An older price arriving late (after a reconnect) is ignored.
      o.id === event.outcomeId && (o.version ?? 0) < event.version ? { ...o, oddsCenti: event.oddsCenti, version: event.version, open: market.status === 'open' } : o,
    ),
  }
}

/**
 * The tab's live updates, for every page under the player layout: prices and market states patch the cached events,
 * and wallet and bet events reload the balances and the bets. A signed-in player also follows their own wallet and bets.
 */
export function useLiveUpdates(player: boolean) {
  const queryClient = useQueryClient()
  useStreamTopics(player ? ['wallet', 'bets'] : [])
  const patch = (event: PriceEvent | MarketEvent) =>
    queryClient.setQueriesData<EventList | EventDetail>({ queryKey: ['events'] }, (data) => {
      if (!data) return data
      if ('items' in data) return { ...data, items: data.items.map((e) => (e.main ? { ...e, main: patchMarket(e.main, event) } : e)) }
      return { ...data, markets: data.markets.map((m) => patchMarket(m, event)) }
    })
  useStreamEvent<PriceEvent>('price', patch)
  useStreamEvent<MarketEvent>('market', patch)
  useStreamEvent('wallet', () => void queryClient.invalidateQueries({ queryKey: ['wallet'] }))
  useStreamEvent('bet', () => void queryClient.invalidateQueries({ queryKey: ['bets'] }))
}

/** A market's name: the feed's type, in words where we have them. */
export function marketName(t: TFunction, market: { type: string; specifiers: string }) {
  switch (market.type) {
    case '1x2':
      return t('player.bet.matchResultShort')
    case 'winner':
      return t('player.bet.winner')
    case 'total':
      return `${t('player.myBets.markets.totalGoals')} ${market.specifiers}`
    default:
      return [market.type, market.specifiers].filter(Boolean).join(' ')
  }
}

/** An outcome's name: the feed's 1, X and 2 are the home side, the draw and the away side; over and under are words. */
export function pickName(t: TFunction, name: string, event: { home: string; away: string }) {
  switch (name) {
    case '1':
      return event.home
    case '2':
      return event.away
    case 'X':
      return t('player.myBets.draw')
    case 'over':
    case 'under':
      return t(`player.inPlay.picks.${name}`)
    default:
      return name
  }
}

export type MatchState = 'live' | 'notStarted' | 'finished'

/** The feed's event status as the pages draw it. */
export const matchState = (status: SportEvent['status']): MatchState => ({ live: 'live', not_started: 'notStarted', finished: 'finished' })[status] as MatchState

/** The sport's key when the pages know it (its name, its chip). */
export const knownSport = (sport: string) => ((sportKeys as readonly string[]).includes(sport) ? (sport as SportKey) : undefined)
