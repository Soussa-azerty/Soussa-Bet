import { useQuery } from '@tanstack/react-query'
import { useSession } from '@/features/auth/session'
import { apiRequest } from '@/shared/api/client'
import { zWallet } from '@/shared/api/generated/zod.gen'
import { fromMillimes } from '@/shared/api/money'

/**
 * The signed-in player's balances in TND, from GET /api/wallet (the site header, Wallet, Withdraw's amount check, the
 * cash-out code page and a game's header). The stream's wallet events reload it; bets, cash-outs and deposits do too.
 * Zero until it loads (`loaded` says when it has), and while signed out.
 */
export function useWallet() {
  const { data: session } = useSession()
  const { data } = useQuery({ queryKey: ['wallet'], queryFn: () => apiRequest('/wallet', zWallet), enabled: session?.role === 'player' })
  const cash = data?.cashMillimes ?? 0
  const bonus = data?.bonusMillimes ?? 0
  return {
    loaded: data !== undefined,
    withdrawable: fromMillimes(data?.withdrawableMillimes ?? 0),
    bonus: fromMillimes(bonus),
    balance: fromMillimes(cash + bonus),
    /** This Tunis month's winnings, the monthly maximum and what's left of it (spec 2026-12-05 § C). */
    monthlyPaid: fromMillimes(data?.monthly.paidMillimes ?? 0),
    monthlyCap: fromMillimes(data?.monthly.capMillimes ?? 0),
    monthlyLeft: fromMillimes(data ? data.monthly.capMillimes - data.monthly.paidMillimes : 0),
  }
}
