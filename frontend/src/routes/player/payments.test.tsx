import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { leaveTo } from '@/shared/lib/leave'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

vi.mock('@/shared/lib/leave', () => ({ leaveTo: vi.fn() }))

afterEach(() => vi.mocked(leaveTo).mockClear())

const deposit = (status: 'pending' | 'succeeded' | 'failed') => ({ ...(examples['GET /deposits/{ref}'].body as object), status })

describe('online deposits on the API', () => {
  it("opens a deposit and goes to the provider's page", async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/deposits', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return HttpResponse.json(examples['POST /deposits'].body as never, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet')
    await user.click(await screen.findByRole('button', { name: /^Deposit / }, { timeout: 5000 }))
    await vi.waitFor(() => expect(leaveTo).toHaveBeenCalledWith('/api/dev/pay/DP-30418'))
    expect(sent).toEqual({ key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { method: 'card', amountMillimes: 50_000 } })
  })

  it("says why a deposit wasn't opened", async () => {
    server.use(http.post('/api/deposits', () => HttpResponse.json({ code: 'ON_BREAK', message: 'break', details: { until: '2026-11-20T10:00:00Z' } }, { status: 403 })))
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet')
    await user.click(await screen.findByRole('button', { name: /^Deposit / }, { timeout: 5000 }))
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(leaveTo).not.toHaveBeenCalled()
  })

  it('back from the provider, asks again until the deposit is confirmed', async () => {
    let asked = 0
    server.use(http.get('/api/deposits/:ref', () => HttpResponse.json(deposit(++asked < 2 ? 'pending' : 'succeeded'))))
    renderOffice('PL-1002', '/wallet/deposits/DP-30418')
    expect(await screen.findByText('Waiting for confirmation from [Payment provider]', undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(await screen.findByText(/^Deposited 50\.000/, undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(asked).toBe(2)
  })

  it("says when the payment didn't go through", async () => {
    server.use(http.get('/api/deposits/:ref', () => HttpResponse.json(deposit('failed'))))
    renderOffice('PL-1002', '/wallet/deposits/DP-30418')
    expect(await screen.findByText("The payment didn't go through", undefined, { timeout: 5000 })).toBeInTheDocument()
  })
})

describe('online withdrawals on the API', () => {
  it('sends a bank withdrawal with an Idempotency-Key', async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/withdrawals', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return HttpResponse.json(examples['POST /withdrawals'].body as never, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/withdraw')
    await user.click(await screen.findByRole('radio', { name: /Bank transfer/ }, { timeout: 5000 }))
    await user.click(screen.getByRole('button', { name: /^Withdraw / }))
    expect(await screen.findByText(/^Withdrawal of 200\.000/, undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(sent).toEqual({ key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { method: 'bank', amountMillimes: 200_000 } })
  })

  it.each([
    ['DEBT_OUTSTANDING', 409, 'An amount is owed on this account. It must be repaid first.'],
    ['LIMIT_REACHED', 409, "You've reached a limit. Try a smaller amount or try again later."],
  ])('shows %s', async (code, status, message) => {
    server.use(http.post('/api/withdrawals', () => HttpResponse.json({ code, message: code }, { status })))
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/withdraw')
    await user.click(await screen.findByRole('radio', { name: /Bank transfer/ }, { timeout: 5000 }))
    await user.click(screen.getByRole('button', { name: /^Withdraw / }))
    expect(await screen.findByText(message, undefined, { timeout: 5000 })).toBeInTheDocument()
  })
})

describe('the monthly maximum winnings (piece C)', () => {
  it('shows what the player has won this month, of the 100,000 TND maximum', async () => {
    renderOffice('PL-1002', '/wallet')
    expect(await screen.findByText('Won this month: 62,500 TND of 100,000 TND', {}, { timeout: 5000 })).toBeInTheDocument()
  })
})
