import { QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { createQueryClient } from '@/app/queryClient'
import { routes } from '@/app/router'

/** Renders the app at path, signed in to the mock API as account (OWNER, SA-01, AD-0142: src/mocks/db.ts). */
export function renderOffice(account: string, path: string) {
  localStorage.setItem('mock-api:session', account)
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={createMemoryRouter(routes, { initialEntries: [path] })} />
    </QueryClientProvider>,
  )
}
