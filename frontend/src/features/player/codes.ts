import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { z } from 'zod'
import { ApiError, apiRequest } from '@/shared/api/client'
import { zCashOutCode, zCodeCancelled } from '@/shared/api/generated/zod.gen'

export type CashOutCode = z.infer<typeof zCashOutCode>

const codeKey = ['cash-out-code'] as const

/**
 * The player's waiting cash-out code (null when there's none). The server keeps only an HMAC of the code, so its
 * digits come back only from a request or a resend; they stay in this cache while the app is open (spec §5.7).
 */
export function useCurrentCode() {
  const queryClient = useQueryClient()
  return useQuery({
    queryKey: codeKey,
    queryFn: async () => {
      try {
        const fresh = await apiRequest('/cash-out-codes/current', zCashOutCode)
        const known = queryClient.getQueryData<CashOutCode | null>(codeKey)
        return known?.ref === fresh.ref && known.code ? { ...fresh, code: known.code } : fresh
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) return null
        throw error
      }
    },
  })
}

export function useRequestCode() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ amountMillimes, key }: { amountMillimes: number; key: string }) =>
      apiRequest('/cash-out-codes', zCashOutCode, { method: 'POST', body: { amountMillimes }, idempotencyKey: key }),
    onSuccess: (code) => queryClient.setQueryData(codeKey, code),
  })
}

/** A new code for the same hold (the old one stops working), once a minute. */
export function useResendCode() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (ref: string) => apiRequest(`/cash-out-codes/${encodeURIComponent(ref)}/resend`, zCashOutCode, { method: 'POST' }),
    onSuccess: (code) => queryClient.setQueryData(codeKey, code),
  })
}

export function useCancelCode() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ ref, key }: { ref: string; key: string }) =>
      apiRequest(`/cash-out-codes/${encodeURIComponent(ref)}`, zCodeCancelled, { method: 'DELETE', idempotencyKey: key }),
    onSuccess: () => queryClient.setQueryData(codeKey, null),
  })
}
