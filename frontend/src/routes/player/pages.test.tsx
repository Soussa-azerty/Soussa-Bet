import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { routes } from '@/app/router'
import i18n from '@/i18n'
import { server } from '@/test/server'

// Every player and sign-up screen anyone can open, rendered signed out.
const publicPaths = [
  '/',
  '/sports',
  '/in-play',
  '/casino',
  '/live-casino',
  '/virtuals',
  '/promotions',
  '/games/bulldog-bonanza',
  '/signup',
  '/signup/details',
  '/signup/verify',
  '/terms',
  '/privacy',
  '/help',
  '/games/blackjack-vip',
]

// The player's own screens, rendered signed in.
const privatePaths = [
  '/my-bets',
  '/wallet',
  '/wallet/withdraw',
  '/wallet/cash-out-code',
  '/account',
  '/account/personal',
  '/account/verification',
  '/account/transfers',
  '/account/game-history',
  '/account/safer-gambling',
  '/account/security',
  '/account/notifications',
]

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

afterEach(() => localStorage.removeItem('mock-api:session'))

describe.each(['en', 'fr', 'ar'])('player screens in %s', (language) => {
  beforeAll(() => i18n.changeLanguage(language))
  afterAll(() => i18n.changeLanguage('en'))

  it.each([...publicPaths, ...privatePaths])('%s renders with every string translated', async (path) => {
    if (privatePaths.includes(path)) localStorage.setItem('mock-api:session', 'PL-1002')
    const router = renderAt(path)
    // Some screens have a phone and a desktop title; CSS shows one, jsdom keeps both.
    expect(await screen.findAllByRole('heading', { level: 1 })).not.toHaveLength(0)
    expect(router.state.location.pathname).toBe(path)
    // A missing key renders as its path ("player.wallet.title"); a missing value leaves "{{n}}".
    expect(document.body.textContent).not.toMatch(/\{\{|\b(?:common|auth|player|account)\.[a-z]/)
  })
})

it('/virtuals only says it is coming: no matches, races or prices without a provider', async () => {
  renderAt('/virtuals')
  await screen.findByRole('heading', { level: 1, name: 'Virtuals' })
  expect(screen.getByRole('main')).toHaveTextContent(/^VirtualsComing soon$/)
})

// The real API answers 401 to all of it, so a signed-out visitor would only see empty pages.
it.each([...privatePaths, '/wallet/deposits/DP-30418'])('%s sends a signed-out visitor to log in and asks for nothing private', async (path) => {
  const asked: string[] = []
  server.use(
    http.all('/api/*', ({ request }) => {
      asked.push(new URL(request.url).pathname)
      return HttpResponse.json({ code: 'UNAUTHENTICATED', message: 'x' }, { status: 401 })
    }),
  )
  const router = renderAt(path)
  await waitFor(() => expect(router.state.location).toMatchObject({ pathname: '/login', state: { from: path } }))
  expect(asked.filter((p) => p !== '/api/session')).toEqual([])
})
