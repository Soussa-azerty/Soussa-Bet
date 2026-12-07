import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { z } from 'zod'
import { apiRequest } from '@/shared/api/client'
import {
  zAccountCreated,
  zAccountPage,
  zAccountRef,
  zAccountStatus,
  zCheckedCode,
  zCounterDashboard,
  zCounterPlayer,
  zCounterPlayers,
  zFundsAsked,
  zGamingReport,
  zGetGameReportResponse,
  zGetJackpotWeeksResponse,
  zLedgerPage,
  zListPlayerGameReturnsResponse,
  zListPlayerReturnsResponse,
  zMoved,
  zNetwork,
  zOverview,
  zPaidOut,
  zPasswordChanged,
  zPasswordResetQueue,
  zPlayerList,
  zRequestDeclined,
  zReserveAdded,
  zRtp,
  zSaveJackpotWeekResponse,
  zSearchRecipientsResponse,
  zSendContext,
  zSettings,
  zSettingsBody,
  zStaffResetPasswordResponse,
  zTopUpDone,
  zTransfersReport,
} from '@/shared/api/generated/zod.gen'

// The back office's calls, with the contract's generated schemas (backend/api/openapi.yaml). Amounts stay in
// millimes here; pages convert with fromMillimes / toMillimes (shared/api/money.ts).

export type SendContext = z.infer<typeof zSendContext>
export type LedgerRow = z.infer<typeof zLedgerPage>['rows'][number]
export type Settings = z.infer<typeof zSettings>
export type Rtp = z.infer<typeof zRtp>
export type JackpotWeek = z.infer<typeof zSaveJackpotWeekResponse>
export type PlayerReturn = z.infer<typeof zListPlayerReturnsResponse>['players'][number]
export type Account = z.infer<typeof zAccountPage>['accounts'][number]
export type NetworkNode = z.infer<typeof zNetwork>['superAdmins'][number]

/** One Idempotency-Key per user action: made when the person submits, reused if that same action is retried. */
export const newActionKey = () => crypto.randomUUID()

/** Money changes every balance, report and ledger page: refetch them all. */
function useInvalidateOffice() {
  const queryClient = useQueryClient()
  return () => queryClient.invalidateQueries({ predicate: (q) => q.queryKey[0] === 'office' })
}

const query = (params: Record<string, string | number | undefined>) => {
  const search = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') search.set(k, String(v))
  const s = search.toString()
  return s ? `?${s}` : ''
}

// ---- reads ----

export const useSendContext = () => useQuery({ queryKey: ['office', 'send-context'], queryFn: () => apiRequest('/office/send-context', zSendContext) })
/** The Send screen's search over everyone below (2 characters or more). */
export const useRecipients = (q: string) =>
  useQuery({
    queryKey: ['office', 'recipients', q],
    queryFn: () => apiRequest(`/office/recipients${query({ q })}`, zSearchRecipientsResponse),
    enabled: q.length >= 2,
    placeholderData: keepPreviousData,
  })

export const useOverview = () => useQuery({ queryKey: ['office', 'overview'], queryFn: () => apiRequest('/office/overview', zOverview) })

export const useNetwork = (q = '') =>
  useQuery({ queryKey: ['office', 'network', q], queryFn: () => apiRequest(`/office/network${query({ q })}`, zNetwork), placeholderData: keepPreviousData })

export type AccountFilter = { role?: 'super_admin' | 'admin' | 'player'; q?: string; cursor?: string }
export const useAccounts = (filter: AccountFilter) =>
  useQuery({ queryKey: ['office', 'accounts', filter], queryFn: () => apiRequest(`/office/accounts${query(filter)}`, zAccountPage), placeholderData: keepPreviousData })

export type LedgerFilter = { events?: string[]; q?: string; from?: string; to?: string; limit?: number; cursor?: string }
export const ledgerQuery = ({ events, ...rest }: LedgerFilter) => query({ ...rest, events: events?.join(',') })
export const useLedger = (filter: LedgerFilter) =>
  useQuery({ queryKey: ['office', 'ledger', filter], queryFn: () => apiRequest(`/office/ledger${ledgerQuery(filter)}`, zLedgerPage), placeholderData: keepPreviousData })
/** The export: the same filters, every row, from the server. */
export const ledgerCsvUrl = (filter: LedgerFilter) => `/api/office/ledger.csv${ledgerQuery({ ...filter, cursor: undefined, limit: undefined })}`

export type Period = { from?: string; to?: string }
/** The gaming report for a period; `period` null (no previous period: all time) asks nothing. */
export const useGamingReport = (period: Period | null) =>
  useQuery({
    enabled: period !== null,
    queryKey: ['office', 'reports', 'gaming', period],
    queryFn: () => apiRequest(`/office/reports/gaming${query(period ?? {})}`, zGamingReport),
  })
/** One game's report over the caller's subtree (piece 6); null for no period asks nothing. */
export const useGameReport = (game: string, period: Period | null) =>
  useQuery({
    enabled: period !== null,
    queryKey: ['office', 'reports', 'game', game, period],
    queryFn: () => apiRequest(`/office/reports/games/${encodeURIComponent(game)}${query(period ?? {})}`, zGetGameReportResponse),
  })
export const useTransfersReport = (period: Period) =>
  useQuery({ queryKey: ['office', 'reports', 'transfers', period], queryFn: () => apiRequest(`/office/reports/transfers${query(period)}`, zTransfersReport) })

export const useSettings = () => useQuery({ queryKey: ['office', 'settings'], queryFn: () => apiRequest('/office/settings', zSettingsBody) })
export const useRtp = () => useQuery({ queryKey: ['office', 'rtp'], queryFn: () => apiRequest('/office/rtp', zRtp) })
export const useJackpotWeeks = () => useQuery({ queryKey: ['office', 'jackpot'], queryFn: () => apiRequest('/office/jackpot', zGetJackpotWeeksResponse) })
/** Each player's real return over the last `days` (7, 30 or 90), with the owner's flags; one player's by game. */
export const usePlayerReturns = (days: number) =>
  useQuery({
    queryKey: ['office', 'rtp-players', days],
    queryFn: () => apiRequest(`/office/rtp/players${query({ days })}`, zListPlayerReturnsResponse),
    placeholderData: keepPreviousData,
  })
export const usePlayerGames = (id: string | null, days: number) =>
  useQuery({
    enabled: id !== null,
    queryKey: ['office', 'rtp-players', days, id],
    queryFn: () => apiRequest(`/office/rtp/players/${encodeURIComponent(id ?? '')}${query({ days })}`, zListPlayerGameReturnsResponse),
  })
/** Accounts waiting for a new password, the longest wait first; one that asked twice is listed once (a reset closes all its requests). */
export const useResetRequests = () =>
  useQuery({
    queryKey: ['office', 'password-reset-requests'],
    queryFn: () => apiRequest('/office/password-reset-requests', zPasswordResetQueue),
    select: ({ items }) => items.filter((r, i) => items.findIndex((first) => first.accountId === r.accountId) === i),
  })

// ---- money (each takes the action's Idempotency-Key) ----

type Keyed<T> = T & { key: string }

/** A money call: the body (typed by `body`, which also says what is sent) goes to `path` with the action's key. */
function useMoney<T extends object, S extends z.ZodType>(schema: S, path: string | ((v: T) => string), body: (v: T) => unknown) {
  const invalidate = useInvalidateOffice()
  return useMutation({
    mutationFn: ({ key, ...v }: Keyed<T>) =>
      apiRequest(typeof path === 'string' ? path : path(v as unknown as T), schema, { method: 'POST', body: body(v as unknown as T), idempotencyKey: key }),
    onSuccess: invalidate,
  })
}

export const useAddFunds = () => useMoney(zReserveAdded, '/office/reserve/additions', (v: { amountMillimes: number; totpCode: string }) => v)
export const useSend = () => useMoney(zMoved, '/office/transfers', (v: { toId: string; amountMillimes: number; note: string }) => v)
export const useTakeBack = () => useMoney(zMoved, '/office/transfers/take-back', (v: { fromId: string; amountMillimes: number }) => v)
/** A week of jackpot; the key keeps a retried save from saving the week after it too. */
export const useSaveJackpot = () => useMoney(zSaveJackpotWeekResponse, '/office/jackpot', (v: { totalMillimes: number; minorPercent: number; stakeShareBP: number }) => v)
export const useFillRequest = () => useMoney(zMoved, (v: { ref: string }) => `/office/funds-requests/${encodeURIComponent(v.ref)}/fill`, () => undefined)
export const useCreateSuperAdmin = () =>
  useMoney(zAccountCreated, '/office/super-admins', (v: { name: string; region: string; mobile: string; password: string; openingFundsMillimes: number }) => v)
export const useCreateAdmin = () =>
  useMoney(
    zAccountCreated,
    '/office/admins',
    (v: { adminName: string; address: string; governorate: string; managerName: string; mobile: string; password: string; openingFundsMillimes: number }) => v,
  )

// ---- changes that move no money ----

function useChange<T, R>(fn: (v: T) => Promise<R>) {
  const invalidate = useInvalidateOffice()
  return useMutation({ mutationFn: fn, onSuccess: invalidate })
}

export const useAskFunds = () =>
  useChange((v: { amountMillimes: number; note: string }) => apiRequest('/office/funds-requests', zFundsAsked, { method: 'POST', body: v }))
export const useDeclineRequest = () =>
  useChange((ref: string) => apiRequest(`/office/funds-requests/${encodeURIComponent(ref)}/decline`, zRequestDeclined, { method: 'POST' }))
export const useSignOut = () => useChange((id: string) => apiRequest(`/office/accounts/${encodeURIComponent(id)}/sign-out`, zAccountRef, { method: 'POST' }))
export const usePause = () =>
  useChange(({ id, pause }: { id: string; pause: boolean }) =>
    apiRequest(`/office/accounts/${encodeURIComponent(id)}/${pause ? 'pause' : 'resume'}`, zAccountStatus, { method: 'POST' }),
  )
export const useSaveSettings = () => useChange((s: Settings) => apiRequest('/office/settings', zSettingsBody, { method: 'PUT', body: s }))
export const useSaveRtp = () => useChange((r: Rtp) => apiRequest('/office/rtp', zRtp, { method: 'PUT', body: r }))
export const useSavePlayerFlags = () =>
  useChange((v: { playerMinBP?: number; playerMaxBP?: number }) => apiRequest('/office/rtp/player-flags', zRtp, { method: 'PUT', body: v }))
export const useChangeMyPassword = () =>
  useMutation({ mutationFn: (v: { current: string; next: string; totpCode: string }) => apiRequest('/office/me/password', zPasswordChanged, { method: 'POST', body: v }) })
export const useStaffReset = () =>
  useChange(({ id, ...body }: { id: string; newPassword: string; mustChange: boolean; sendSms: boolean }) =>
    apiRequest(`/office/accounts/${encodeURIComponent(id)}/password`, zStaffResetPasswordResponse, { method: 'POST', body }),
  )

// ---- the counter (admin) ----

export type CounterPlayer = z.infer<typeof zCounterPlayer>
export type CheckedCode = z.infer<typeof zCheckedCode>

export const useCounter = () => useQuery({ queryKey: ['office', 'counter'], queryFn: () => apiRequest('/office/counter', zCounterDashboard) })
export const useCounterPlayers = (q: string) =>
  useQuery({ queryKey: ['office', 'counter', 'players', q], queryFn: () => apiRequest(`/office/counter/players${query({ q })}`, zCounterPlayers), placeholderData: keepPreviousData })
export const useCounterPlayer = (id: string | undefined) =>
  useQuery({
    queryKey: ['office', 'counter', 'player', id],
    queryFn: () => apiRequest(`/office/counter/players/${encodeURIComponent(id ?? '')}`, zCounterPlayer),
    enabled: !!id,
  })
export type PlayerFilter = { filter?: 'all' | 'today' | 'onBreak'; q?: string; cursor?: string }
export const usePlayerList = (f: PlayerFilter) =>
  useQuery({ queryKey: ['office', 'players', f], queryFn: () => apiRequest(`/office/players${query(f)}`, zPlayerList), placeholderData: keepPreviousData })

export const useTopUp = () => useMoney(zTopUpDone, '/office/counter/top-ups', (v: { playerId: string; amountMillimes: number }) => v)
export const useCashOut = () => useMoney(zPaidOut, '/office/counter/cash-outs', (v: { playerId: string; amountMillimes: number }) => v)
export const usePayCode = () => useMoney(zPaidOut, (v: { ref: string; code: string }) => `/office/counter/codes/${encodeURIComponent(v.ref)}/pay`, (v) => ({ code: v.code }))
export const useCreatePlayer = () =>
  useMoney(zAccountCreated, '/office/players', (v: { fullName: string; dob: string; mobile: string; email: string; password: string; firstTopUpMillimes: number }) => v)
export const useCheckCode = () =>
  useMutation({ mutationFn: (code: string) => apiRequest('/office/counter/codes/check', zCheckedCode, { method: 'POST', body: { code } }) })
