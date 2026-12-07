import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { z } from 'zod'
import { apiRequest } from '@/shared/api/client'
import { zDeposit, zWithdrawal } from '@/shared/api/generated/zod.gen'

export type DepositMethod = z.infer<typeof zDeposit>['method']
export type WithdrawalMethod = z.infer<typeof zWithdrawal>['method']

/** Opens a deposit with the payment provider; its redirectUrl is the provider's page. Nothing is credited before the provider confirms (spec §5.14). */
export function useCreateDeposit() {
  return useMutation({
    mutationFn: ({ key, ...body }: { method: DepositMethod; amountMillimes: number; key: string }) =>
      apiRequest('/deposits', zDeposit, { method: 'POST', body, idempotencyKey: key }),
  })
}

/** A deposit back from the provider's page, asked for again every 2 seconds until the provider has answered; once credited, the balances are fetched again. */
export function useDeposit(ref: string) {
  const queryClient = useQueryClient()
  return useQuery({
    queryKey: ['deposits', ref],
    queryFn: async () => {
      const deposit = await apiRequest(`/deposits/${encodeURIComponent(ref)}`, zDeposit)
      if (deposit.status === 'succeeded') void queryClient.invalidateQueries({ queryKey: ['wallet'] })
      return deposit
    },
    refetchInterval: (query) => (query.state.data?.status === 'pending' ? 2000 : false),
  })
}

/** Pays cash out through the provider; the amount is held until it reports back (movements show it pending). */
export function useCreateWithdrawal() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ key, ...body }: { method: WithdrawalMethod; amountMillimes: number; key: string }) =>
      apiRequest('/withdrawals', zWithdrawal, { method: 'POST', body, idempotencyKey: key }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['wallet'] }),
  })
}
