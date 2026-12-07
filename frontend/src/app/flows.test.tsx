import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from './queryClient'
import { routes } from './router'

// Leaving for the payment provider's page is a full navigation, which jsdom can't do: each test says where it goes.
const leave = vi.hoisted(() => ({ to: (_url: string) => {} }))
vi.mock('@/shared/lib/leave', () => ({ leaveTo: (url: string) => leave.to(url) }))

// Mock accounts from src/mocks/db.ts. Pages load lazily, and a full parallel run is slow, so first lookups wait up to 5 s.
function renderAt(path: string, account?: string) {
  if (account) localStorage.setItem('mock-api:session', account)
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

describe('player money', () => {
  it('picks two prices into a double and places it, with the balance from the wallet', async () => {
    const user = userEvent.setup()
    renderAt('/sports', 'PL-1002')
    expect(await screen.findAllByText('1,250.000 TND', undefined, { timeout: 5000 })).not.toHaveLength(0) // cash 1,180 + bonus 70
    // The desktop column and the phone sheet hold the same slip; jsdom shows both.
    const pick = async (name: string) => user.click((await screen.findAllByRole('checkbox', { name }, { timeout: 5000 }))[0]!)
    await pick('Espérance de Tunis at 1.45')
    await pick('Inter at 2.70')
    expect(screen.getAllByText('Stake (2-fold multiple)')).not.toHaveLength(0)
    await user.click(screen.getAllByRole('button', { name: 'Place bet · 20.000 TND' })[0]!)
    expect(await screen.findAllByText('Bet placed. Good luck!', undefined, { timeout: 5000 })).not.toHaveLength(0)
    expect(screen.getAllByText(/BT-40112/)).not.toHaveLength(0)
  })

  it("deposits through the provider's page and comes back to the credited deposit", async () => {
    const user = userEvent.setup()
    const router = renderAt('/wallet', 'PL-1002')
    leave.to = (url) => void router.navigate(url) // the mock API's provider page is the return page
    await user.click(await screen.findByRole('button', { name: 'Deposit 50.000 TND' }, { timeout: 5000 }))
    expect(await screen.findByText('Deposited 50.000 TND', undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/wallet/deposits/DP-30418')
  })
})

describe('counter', () => {
  it('checks a cash-out code, then pays it', async () => {
    const user = userEvent.setup()
    renderAt('/admin/counter/code', 'AD-0142')
    await user.type(await screen.findByLabelText("Code from the player's phone", undefined, { timeout: 5000 }), '482 917')
    await user.click(screen.getByRole('button', { name: 'Check code' }))
    await user.click(await screen.findByRole('button', { name: 'Pay out 200.000 TND to Yassine' }))
    expect(await screen.findByText('Paid 200.000 TND to Yassine Mansouri')).toBeInTheDocument()
    expect(screen.getByText('Recorded in the ledger · CC-21010')).toBeInTheDocument()
  })

  it('refuses a code nobody made', async () => {
    const user = userEvent.setup()
    renderAt('/admin/counter/code', 'AD-0142')
    const code = await screen.findByLabelText("Code from the player's phone", undefined, { timeout: 5000 })
    await user.clear(code)
    await user.type(code, '111 111')
    await user.click(screen.getByRole('button', { name: 'Check code' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('No waiting code matches')
  })

  it('pays a counter cash-out in one step', async () => {
    const user = userEvent.setup()
    renderAt('/admin/counter/cash-out', 'AD-0142')
    await user.click(await screen.findByRole('button', { name: 'Pay out 100.000 TND to Ines' }, { timeout: 5000 }))
    expect(await screen.findByText('Paid 100.000 TND to Ines Gharbi')).toBeInTheDocument()
  })
})

describe('sign-up', () => {
  it('checks each step before moving on', async () => {
    const user = userEvent.setup()
    const router = renderAt('/signup')
    const next = await screen.findByRole('button', { name: 'Continue' }, { timeout: 5000 })
    await user.click(next)
    expect(screen.getByText('Enter your 8-digit mobile number')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/signup')

    await user.type(screen.getByLabelText('Mobile number'), '20 123 456')
    await user.type(screen.getByLabelText('Email'), 'yassine@example.com')
    await user.type(screen.getByLabelText('Password'), 'Bulldog-7392')
    await user.click(next)
    // A valid step texts a code to the mobile first (backend Task 7.2); the number is proven before step 2.
    expect(await screen.findByText('Enter the code we texted', undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/signup')
  })
})
