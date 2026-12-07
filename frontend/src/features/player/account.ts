import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { sessionSchema } from '@/features/auth/api'
import { sessionQueryKey } from '@/features/auth/session'
import { ApiError, apiRequest } from '@/shared/api/client'
import {
  zCounterOptions,
  zFavourites,
  zMe,
  zMovements,
  zCashbackStatus,
  zMySessions,
  zNotifications,
  zPreferencesSaved,
  zSafer,
  zSignupChallenge,
  zSignupVerified,
  zUploadUrl,
  zVerification,
  zVerificationDecision,
  zVerificationQueue,
  zWallet,
} from '@/shared/api/generated/zod.gen'

// The player's account on the API (plan Task 7.8): sign-up, profile, verification, wallet history, safer gambling,
// security, notifications and favourites; and the reviewer's proof-of-address queue.

export type Me = z.infer<typeof zMe>
export type Verification = z.infer<typeof zVerification>
export type Safer = z.infer<typeof zSafer>
export type Movement = z.infer<typeof zMovements>['rows'][number]
export type MySessions = z.infer<typeof zMySessions>
export type Preferences = z.infer<typeof zPreferencesSaved>['preferences']

const query = (params: Record<string, string | number | undefined>) => {
  const search = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') search.set(k, String(v))
  const s = search.toString()
  return s ? `?${s}` : ''
}

// ---- sign-up ----

export const useCounters = (governorate: string) =>
  useQuery({
    queryKey: ['counters', governorate],
    queryFn: () => apiRequest(`/counters${query({ governorate })}`, zCounterOptions),
    enabled: governorate !== '',
  })

export const useStartSignup = () =>
  useMutation({
    mutationFn: (body: { mobile: string; turnstileToken: string }) =>
      apiRequest('/signup/mobile-challenges', zSignupChallenge, { method: 'POST', body }),
  })

export const useVerifySignup = () =>
  useMutation({
    mutationFn: ({ challengeId, ...body }: { challengeId: string; mobile: string; code: string }) =>
      apiRequest(`/signup/mobile-challenges/${encodeURIComponent(challengeId)}/verify`, zSignupVerified, { method: 'POST', body }),
  })

export type SignupBody = {
  verificationToken: string
  email?: string
  password: string
  firstName: string
  lastName: string
  dob: string
  governorate: string
  address: string
  counterId: string
  offer: 'sports' | 'casino' | 'none'
  marketing: boolean
  termsAccepted: boolean
}

/** Opens the account and signs in on this browser: the session query gets the answer. */
export function useSignup() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: SignupBody) => apiRequest('/signup', sessionSchema, { method: 'POST', body }),
    onSuccess: (session) => queryClient.setQueryData(sessionQueryKey, session),
  })
}

// ---- the player's own ----

export const useMe = () => useQuery({ queryKey: ['me'], queryFn: () => apiRequest('/me', zMe) })

export type MePatch = Partial<Pick<Me, 'language' | 'oddsFormat' | 'marketing'>> & { email?: string; address?: string }
export function usePatchMe() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: MePatch) => apiRequest('/me', zMe, { method: 'PATCH', body }),
    onSuccess: (me) => queryClient.setQueryData(['me'], me),
  })
}

export const useVerification = () => useQuery({ queryKey: ['me', 'verification'], queryFn: () => apiRequest('/me/verification', zVerification) })

/** Verification steps still to do (the account menu's badge). */
export const stepsToDo = (v: Verification | undefined) => (v ? v.steps.filter((s) => s.status === 'todo' || s.status === 'rejected').length : 0)

/** Proof of address: ask for an upload URL, PUT the file straight to it (the bucket), then submit the key. */
export function useUploadProof() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (file: File) => {
      const target = await apiRequest('/me/verification/proof-of-address/upload-url', zUploadUrl, {
        method: 'POST',
        body: { contentType: file.type, sizeBytes: file.size },
      })
      const put = await fetch(target.url, { method: 'PUT', body: file, headers: { 'Content-Type': file.type } }).catch(() => null)
      if (!put?.ok) throw new ApiError(put?.status ?? 0, 'UPLOAD_FAILED', 'The file could not be uploaded.')
      return apiRequest('/me/verification/proof-of-address', zVerification, { method: 'POST', body: { objectKey: target.objectKey } })
    },
    onSuccess: (v) => queryClient.setQueryData(['me', 'verification'], v),
  })
}

export const useWalletBalances = () => useQuery({ queryKey: ['wallet'], queryFn: () => apiRequest('/wallet', zWallet) })
/** What a withdrawal now would cost in cashback (spec §5.9): the pending amount, when it's paid, and whether a withdrawal cancels it. */
export const useCashbackStatus = () => useQuery({ queryKey: ['cashback', 'status'], queryFn: () => apiRequest('/cashback/status', zCashbackStatus) })

export type MovementFilter = { type?: 'deposits' | 'cash' | 'withdrawals' | 'cashback'; from?: string; to?: string; cursor?: string }
export const useMovements = (filter: MovementFilter) =>
  useQuery({
    queryKey: ['wallet', 'movements', filter],
    queryFn: () => apiRequest(`/wallet/movements${query(filter)}`, zMovements),
    placeholderData: keepPreviousData,
  })
/** The statement download: the same filters, every row, from the server. */
export const statementCsvUrl = (filter: MovementFilter) => `/api/wallet/statement.csv${query({ ...filter, cursor: undefined })}`

export const useSafer = () => useQuery({ queryKey: ['me', 'safer'], queryFn: () => apiRequest('/me/safer-gambling', zSafer) })

type SaferChange =
  | { path: 'loss-limit'; body: { period: 'day' | 'week' | 'month'; amountMillimes: number | null } }
  | { path: 'reality-check'; body: { minutes: number | null } }
  | { path: 'break'; body: { length: '24h' | '7d' | '30d' } }
  | { path: 'self-exclusion'; body: { months: number } }
export function useSaferChange() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ path, body }: SaferChange) =>
      apiRequest(`/me/safer-gambling/${path}`, zSafer, { method: path === 'break' || path === 'self-exclusion' ? 'POST' : 'PUT', body }),
    onSuccess: (s) => queryClient.setQueryData(['me', 'safer'], s),
  })
}

export const useMySessions = () => useQuery({ queryKey: ['me', 'sessions'], queryFn: () => apiRequest('/me/sessions', zMySessions) })

export const useNotifications = () => useQuery({ queryKey: ['me', 'notifications'], queryFn: () => apiRequest('/me/notifications', zNotifications) })

export type PreferencesPatch = Partial<Record<Exclude<keyof Preferences, 'security'>, Partial<Preferences['cashback']>>>
export function useSavePreferences() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: PreferencesPatch) => apiRequest('/me/notification-preferences', zPreferencesSaved, { method: 'PUT', body }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['me', 'notifications'] }),
  })
}

export const useFavourites = () => useQuery({ queryKey: ['me', 'favourites'], queryFn: () => apiRequest('/me/favourites', zFavourites) })

export function useToggleFavourite() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ slug, on }: { slug: string; on: boolean }) =>
      apiRequest(`/me/favourites/${encodeURIComponent(slug)}`, z.null(), { method: on ? 'PUT' : 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['me', 'favourites'] }),
  })
}

// ---- the reviewer (owner, O7) ----

export const useVerificationQueue = () =>
  useQuery({ queryKey: ['office', 'verifications'], queryFn: () => apiRequest('/office/verifications', zVerificationQueue) })

export function useDecideVerification() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, approve, reason }: { id: string; approve: boolean; reason?: string }) =>
      apiRequest(`/office/verifications/${encodeURIComponent(id)}/${approve ? 'approve' : 'reject'}`, zVerificationDecision, {
        method: 'POST',
        body: approve ? undefined : { reason },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['office', 'verifications'] }),
  })
}
