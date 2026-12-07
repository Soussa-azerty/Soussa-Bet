import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { createQueryClient } from './queryClient'
import { routes } from './router'

// Every back-office screen, signed in as its role (mock accounts in src/mocks/db.ts), in each language.
const screens: Array<[account: string, path: string]> = [
  ...['overview', 'add-funds', 'send', 'network', 'network/new', 'accounts', 'rtp', 'ledger', 'settings', 'settings/password'].map((p) => ['OWNER', `/owner/${p}`] as [string, string]),
  ...['overview', 'send', 'send?to=0157', 'admins', 'admins/new', 'transfers', 'gaming', 'gaming/crash-kennel', 'ledger'].map((p) => ['SA-01', `/super-admin/${p}`] as [string, string]),
  ...['counter', 'counter/cash-out?player=P-105310', 'counter/code', 'create-player', 'players', 'transfers', 'games'].map((p) => ['AD-0142', `/admin/${p}`] as [string, string]),
]

describe.each(['en', 'fr', 'ar'])('back office in %s', (language) => {
  beforeAll(() => i18n.changeLanguage(language))
  afterAll(() => i18n.changeLanguage('en'))

  it.each(screens)('%s · %s renders with every string translated', async (account, path) => {
    localStorage.setItem('mock-api:session', account)
    render(
      <QueryClientProvider client={createQueryClient()}>
        <RouterProvider router={createMemoryRouter(routes, { initialEntries: [path] })} />
      </QueryClientProvider>,
    )
    expect(await screen.findAllByRole('heading', { level: 1 }, { timeout: 5000 })).not.toHaveLength(0)
    // A missing key renders as its path ("owner.addFunds.done"); a missing value leaves "{{amount}}".
    expect(document.body.textContent).not.toMatch(/\{\{|\b(?:common|auth|backOffice|owner|superAdmin|admin)\.[a-z]+[A-Z.]/)
  })
})
