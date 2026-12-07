import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { z } from 'zod'
import { apiRequest } from '@/shared/api/client'
import {
  zGame,
  zGameList,
  zGameRounds,
  zGetDemoBalanceResponse,
  zGetJackpotPoolResponse,
  zLaunchGameResponse,
  zListTopGamesResponse,
} from '@/shared/api/generated/zod.gen'
import type { Art } from '@/shared/ui/GameArt'

// The casino on the API (plan Task 10.8): the lobby, a game, its launch, and the player's game history.

export type Game = z.infer<typeof zGame>
export type GameKind = Game['kind']

const search = (params: Record<string, string | string[] | undefined>) => {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) for (const one of [v ?? []].flat()) if (one !== '') s.append(k, one)
  return s.size ? `?${s}` : ''
}

/**
 * Every game the filters ask for, all pages. shortcut: reads the whole (filtered) catalogue so the lobby's chips can
 * count and filter New and Favourites here; when a real aggregator's catalogue runs to thousands, page the grid instead.
 */
export function useGames(filter: { kind?: GameKind; q?: string; provider?: string } = {}) {
  return useQuery({
    queryKey: ['games', filter],
    queryFn: async ({ signal }) => {
      const items: Game[] = []
      let cursor: string | undefined
      do {
        const page = await apiRequest(`/games${search({ ...filter, q: filter.q?.trim(), cursor })}`, zGameList, { signal })
        items.push(...page.items)
        cursor = page.nextCursor
      } while (cursor)
      return items
    },
    placeholderData: keepPreviousData,
  })
}

export const useGame = (slug: string) => useQuery({ queryKey: ['games', slug], queryFn: () => apiRequest(`/games/${encodeURIComponent(slug)}`, zGame) })

/** The URL the game's iframe loads, asked again for every visit: a real-money launch token works once. */
export const useLaunch = (slug: string, mode: 'real' | 'demo', language: string, enabled: boolean) =>
  useQuery({
    enabled,
    queryKey: ['games', slug, 'launch', mode, language],
    queryFn: () => apiRequest(`/games/${encodeURIComponent(slug)}/launch`, zLaunchGameResponse, { method: 'POST', body: { mode, language } }),
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  })

/** Today's play money for demo games (piece 2: 100 TND per Tunis day), refreshed while a demo game is open. */
export const useDemoBalance = (enabled: boolean) =>
  useQuery({ enabled, queryKey: ['me', 'demo-balance'], queryFn: () => apiRequest('/me/demo-balance', zGetDemoBalanceResponse), refetchInterval: 5_000 })

/** The lobby's most-played row: games by real-money rounds of the last 30 days, each with its biggest win. */
export const useTopGames = () => useQuery({ queryKey: ['casino', 'top'], queryFn: () => apiRequest('/games/top', zListTopGamesResponse) })

/** The weekly jackpot a real-money stake can win now (Minor and Major, growing with the stakes) and the week's winners, refreshed every 15 seconds. */
export const useJackpot = () =>
  useQuery({ queryKey: ['casino', 'jackpot'], queryFn: () => apiRequest('/casino/jackpot', zGetJackpotPoolResponse), refetchInterval: 15_000 })

export const useGameRounds = (filter: { type?: GameKind[]; from: string; to: string }) =>
  useQuery({
    queryKey: ['me', 'game-rounds', filter],
    queryFn: () => apiRequest(`/me/game-rounds${search({ ...filter, limit: '200' })}`, zGameRounds),
    placeholderData: keepPreviousData,
  })

const arts: Art[] = ['stripes', 'ring', 'dots', 'split', 'bars']
/** shortcut: the API sends no artwork until an aggregator (O4) gives thumbnails; each game gets one of the patterns, by slug. */
export const artFor = (slug: string): Art => arts[[...slug].reduce((n, c) => n + c.charCodeAt(0), 0) % arts.length]!

/** The kind's label key: a live game show reads "Game show", other live games "Live table". */
export const kindKey = (game: Pick<Game, 'kind' | 'category'>) => (game.kind === 'live' && game.category === 'gameShows' ? 'gameShow' : game.kind)
