import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { resetSession } from '@/features/auth/session'
import { ApiError, isUnauthenticated } from '@/shared/api/client'

// Retry only what a retry can fix: lost connection and server errors.
const retryTransient = (failureCount: number, error: Error) =>
  failureCount < 2 && error instanceof ApiError && (error.status === 0 || error.status >= 500)

export function createQueryClient() {
  // The server signed this device out (password reset, newer sign-in): drop everything and let the route guards send the user to log in.
  const signOutIfUnauthenticated = (error: Error) => {
    if (isUnauthenticated(error)) resetSession(queryClient, null)
  }

  const queryClient = new QueryClient({
    queryCache: new QueryCache({ onError: signOutIfUnauthenticated }),
    mutationCache: new MutationCache({ onError: signOutIfUnauthenticated }),
    defaultOptions: {
      queries: { staleTime: 30_000, retry: retryTransient },
      // Never retry a mutation automatically: it could move money twice.
      mutations: { retry: false },
    },
  })
  return queryClient
}
