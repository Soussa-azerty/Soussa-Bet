import type { TFunction } from 'i18next'
import { useSearchParams } from 'react-router'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes } from '@/shared/api/money'
import { useCounterPlayer, useCounterPlayers, type LedgerRow } from './queries'

// The counter screens' logic (routes/admin): refusals in words, the chosen player, and the ledger rows of its cash.

/** What staff read when the counter API refuses: a wrong code with the tries left, a lock (until when), a limit by name. */
export function refusalText(t: TFunction, error: unknown, name: string, time: (iso: string) => string): string {
  if (!(error instanceof ApiError)) return t(errorKey(error))
  const d = (error.details ?? {}) as { attemptsLeft?: number; limit?: string; until?: string }
  switch (error.code) {
    case 'CODE_INVALID':
      // Without a name it's a code check: no waiting code matched.
      return [name ? t('admin.counter.wrongCode', { name }) : t('admin.counter.codeUnknown'), d.attemptsLeft === undefined ? '' : t('admin.counter.attemptsLeft', { count: d.attemptsLeft })].join(' ').trim()
    case 'CODE_LOCKED':
      return d.until ? t('admin.counter.checksLocked', { time: time(d.until) }) : t('admin.counter.codeLocked')
    case 'CODE_EXPIRED':
      return t('admin.counter.codeExpired')
    case 'LIMIT_REACHED':
      if (d.limit === 'DRAWER' || d.limit === 'DAILY_CASHOUT' || d.limit === 'SMS_CAP') return t(`admin.counter.limits.${d.limit}`)
  }
  return t(errorKey(error))
}

/**
 * The player chosen at the counter: ?player=<id> (kept across the three tabs, set by the Players page), else the first one
 * the counter lists; with their balances from the API.
 */
export function useSelectedPlayer() {
  const [params, setParams] = useSearchParams()
  const first = useCounterPlayers('').data?.players[0]?.id
  const { data: player } = useCounterPlayer(params.get('player') ?? first)
  return { player, choose: (id: string) => setParams({ player: id }, { replace: true }) }
}

export type CounterKind = 'topUp' | 'cashOut' | 'codeCashOut' | 'received' | 'returned'

type CounterRow = { when: string; kind: CounterKind; who: string; id: string; ref: string; staff: string; cashIn?: number; cashOut?: number }

/**
 * The ledger rows that move this counter's cash, as the page shows them; anything else (a code asked for or released,
 * which only moves a player's hold) is left out.
 */
export function counterRow(r: LedgerRow, me: string | undefined): CounterRow | null {
  const amount = fromMillimes(r.amountMillimes ?? 0)
  const base = { when: r.at, ref: r.ref, staff: r.by?.name ?? '' }
  const player = (p?: { id: string; name: string }) => ({ who: p?.name ?? '', id: p?.id ?? '' })
  // Cash comes in with a top-up (counter → player) and goes out at the desk (player → counter).
  if (r.kind === 'top_up' && r.from?.id === me) return { ...base, kind: 'topUp', ...player(r.to), cashIn: amount }
  if (r.kind === 'withdrawal' && r.to?.id === me) return { ...base, kind: 'cashOut', ...player(r.from), cashOut: amount }
  if (r.kind === 'code_payout' && r.to?.id === me) return { ...base, kind: 'codeCashOut', ...player(r.from), cashOut: amount }
  // Float from or back to the super admin: the counter's balance, not the drawer.
  const sa = (p?: { id: string; name: string }) => ({ who: p ? `${p.id} · ${p.name}` : '', id: '' })
  if (r.kind === 'transfer' && r.to?.id === me) return { ...base, kind: 'received', ...sa(r.from), cashIn: amount }
  if (r.kind === 'take_back' && r.from?.id === me) return { ...base, kind: 'returned', ...sa(r.to), cashOut: amount }
  return null
}
