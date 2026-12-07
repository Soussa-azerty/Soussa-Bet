import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

describe('player cash-out code on the API', () => {
  it('asks for a code from Withdraw and shows its digits', async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/cash-out-codes', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return HttpResponse.json(examples['POST /cash-out-codes'].body as never, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/withdraw')
    await user.click(await screen.findByRole('button', { name: 'Get cash-out code' }, { timeout: 5000 }))
    expect(await screen.findByText('482 917', undefined, { timeout: 5000 })).toBeInTheDocument()
    expect(sent).toEqual({ key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { amountMillimes: 200_000 } })
  })

  it('opens the waiting code when the player already has one', async () => {
    server.use(
      http.post('/api/cash-out-codes', () =>
        HttpResponse.json({ code: 'CONFLICT', message: 'waiting', details: { reason: 'CODE_ACTIVE' } }, { status: 409 }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/withdraw')
    await user.click(await screen.findByRole('button', { name: 'Get cash-out code' }, { timeout: 5000 }))
    expect(await screen.findByText('Ref CC-21011', undefined, { timeout: 5000 })).toBeInTheDocument()
  })

  it('shows the waiting code from the API, its new digits after a resend, and cancels it', async () => {
    let cancelled: { ref: unknown; key: string | null } | undefined
    server.use(
      http.delete('/api/cash-out-codes/:ref', ({ request, params }) => {
        cancelled = { ref: params.ref, key: request.headers.get('Idempotency-Key') }
        return HttpResponse.json(examples['DELETE /cash-out-codes/{ref}'].body as never)
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/cash-out-code')
    expect(await screen.findByText('Ref CC-21011', undefined, { timeout: 5000 })).toBeInTheDocument()
    // The server keeps only a hash: the digits aren't known until a resend.
    expect(screen.getByText('••• •••')).toBeInTheDocument()
    expect(screen.getByText('0142 · Ariana Soghra')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Resend SMS' }))
    expect(await screen.findByText('715 302')).toBeInTheDocument()
    expect(screen.getByText('We sent your code again.')).toBeInTheDocument()

    // jsdom has no <dialog> methods: press the dialog's own button.
    const dialog = document.querySelector('dialog')!
    Object.assign(dialog, { close: () => {} })
    await user.click(within(dialog).getByRole('button', { name: 'Cancel code', hidden: true }))
    expect(await screen.findByText('Code cancelled')).toBeInTheDocument()
    expect(cancelled).toEqual({ ref: 'CC-21011', key: expect.stringMatching(/^[0-9a-f-]{36}$/) })
  })

  it("texts the player's own mobile and takes the hold off once", async () => {
    server.use(http.get('/api/me', () => HttpResponse.json({ ...(examples['GET /me'].body as object), mobile: '+21698765789' })))
    const user = userEvent.setup()
    renderOffice('PL-1002', '/wallet/cash-out-code')
    await screen.findByText('Ref CC-21011', undefined, { timeout: 5000 })
    // GET /wallet: cash 1,180 (already without the code's 200, which sits in hold), bonus 70, withdrawable 1,180.
    const row = (name: string) => screen.getByText(name, { selector: 'dt' }).closest('div')!
    await waitFor(() => expect(row('Still withdrawable')).toHaveTextContent('1,180.000'))
    expect(row('Balance')).toHaveTextContent('1,450.000')
    expect(row('On hold for this code')).toHaveTextContent('200.000')

    await user.click(screen.getByRole('button', { name: 'Resend SMS' }))
    expect(await screen.findByText(/We've also sent it by SMS to .*\+216 •• ••• 789/)).toBeInTheDocument()
  })
})

describe('cashback warnings from the API', () => {
  let asked = false
  const status = (body: { pendingEstimateMillimes: number; payoutAt: string | null; withdrawalCancels: boolean }) => {
    asked = false
    server.use(
      http.get('/api/cashback/status', () => {
        asked = true
        return HttpResponse.json(body)
      }),
    )
  }

  it('warns on Withdraw with the pending cashback and its payout time', async () => {
    status({ pendingEstimateMillimes: 12_345, payoutAt: '2026-10-18T08:00:00Z', withdrawalCancels: true })
    renderOffice('PL-1002', '/wallet/withdraw')
    expect(await screen.findByText(/You'd lose 12\.345 TND pending\. Wait until after 09:00 to keep it\./, undefined, { timeout: 5000 })).toBeInTheDocument()
  })

  it('names the cashback day the waiting code cancelled, from the API', async () => {
    // The example code was asked for on 17 Oct at 18:58 Tunis: the 18 Oct 09:00 payout is the one it skips.
    status({ pendingEstimateMillimes: 0, payoutAt: '2026-10-18T08:00:00Z', withdrawalCancels: false })
    renderOffice('PL-1002', '/wallet/cash-out-code')
    expect(await screen.findByText('No cashback on 18 Oct', undefined, { timeout: 5000 })).toBeInTheDocument()
  })

  it("names no cashback day when the code isn't within 24 hours of a payout, or cashback isn't set", async () => {
    status({ pendingEstimateMillimes: 0, payoutAt: '2026-10-19T08:00:00Z', withdrawalCancels: false })
    renderOffice('PL-1002', '/wallet/cash-out-code')
    await screen.findByText('Ref CC-21011', undefined, { timeout: 5000 })
    await waitFor(() => expect(asked).toBe(true))
    await new Promise((r) => setTimeout(r, 50)) // the answer renders
    expect(screen.queryByText(/^No cashback on/)).not.toBeInTheDocument()
  })

  it("doesn't warn on Withdraw when a withdrawal would cancel nothing", async () => {
    status({ pendingEstimateMillimes: 0, payoutAt: '2026-10-18T08:00:00Z', withdrawalCancels: false })
    renderOffice('PL-1002', '/wallet/withdraw')
    await screen.findByRole('button', { name: 'Get cash-out code' }, { timeout: 5000 })
    await waitFor(() => expect(asked).toBe(true))
    await new Promise((r) => setTimeout(r, 50)) // the answer renders
    expect(screen.queryByText("This withdrawal cancels today's cashback")).not.toBeInTheDocument()
  })
})
