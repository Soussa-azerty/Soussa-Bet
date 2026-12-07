import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { getSession, login, logout, type Role, type Session } from './api'

export const sessionQueryKey = ['session'] as const

export const roleHome: Record<Role, string> = {
  owner: '/owner',
  super_admin: '/super-admin',
  admin: '/admin',
  player: '/',
}

/** undefined while loading, null when signed out. */
export const useSession = () => useQuery({ queryKey: sessionQueryKey, queryFn: getSession, throwOnError: true })

/** Swaps the signed-in account and drops every other cached query, so nothing from the previous account stays on screen. */
export function resetSession(queryClient: QueryClient, session: Session | null) {
  queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== sessionQueryKey[0] })
  queryClient.setQueryData(sessionQueryKey, session)
}

export function useLogin() {
  const queryClient = useQueryClient()
  return useMutation({ mutationFn: login, onSuccess: (session) => resetSession(queryClient, session) })
}

export function useLogout() {
  const queryClient = useQueryClient()
  // Only clear locally once the server confirms; otherwise the device would look signed out while still holding the account.
  return useMutation({ mutationFn: logout, onSuccess: () => resetSession(queryClient, null) })
}
