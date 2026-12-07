import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { counterRow } from '@/features/office/counter'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

const example = (key: keyof typeof examples) => HttpResponse.json(examples[key].body as never, { status: examples[key].status })

describe('counter on the API', () => {
  it('pays out in one step, with no SMS code, and an Idempotency-Key', async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/office/counter/cash-outs', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return example('POST /office/counter/cash-outs')
      }),
    )
    const user = userEvent.setup()
    renderOffice('AD-0142', '/admin/counter/cash-out')
    await user.click(await screen.findByRole('button', { name: 'Pay out 100.000 TND to Ines' }, { timeout: 5000 }))
    expect(await screen.findByText('Paid 100.000 TND to Ines Gharbi')).toBeInTheDocument()
    expect(sent).toEqual({ key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { playerId: 'P-104871', amountMillimes: 100_000 } })
  })

  it('asks for no SMS code', async () => {
    renderOffice('AD-0142', '/admin/counter/cash-out')
    expect(await screen.findByRole('button', { name: 'Pay out 100.000 TND to Ines' }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Text a code/ })).toBeNull()
    expect(screen.queryByText('Code from the SMS')).toBeNull()
  })

  it("tells staff the player's pending cashback a cash-out would cancel", async () => {
    renderOffice('AD-0142', '/admin/counter/cash-out')
    expect(await screen.findByText(/^Pending cashback: 1\.234 TND\./, undefined, { timeout: 5000 })).toBeInTheDocument()
  })

  it("doesn't warn when a cash-out would cancel no cashback", async () => {
    const body = examples['GET /office/counter/players/{id}'].body
    server.use(
      http.get('/api/office/counter/players/:id', () =>
        HttpResponse.json({ ...body, cashback: { pendingEstimateMillimes: 0, payoutAt: null, withdrawalCancels: false } }),
      ),
    )
    renderOffice('AD-0142', '/admin/counter/cash-out')
    await screen.findByRole('button', { name: 'Pay out 100.000 TND to Ines' }, { timeout: 5000 })
    expect(screen.queryByText(/cancels today's cashback/)).toBeNull()
  })

  it('says until when code checks are paused after too many wrong codes', async () => {
    server.use(
      http.post('/api/office/counter/codes/check', () =>
        HttpResponse.json({ code: 'CODE_LOCKED', message: 'locked', details: { until: '2026-10-17T18:45:00Z' } }, { status: 423 }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('AD-0142', '/admin/counter/code')
    await user.type(await screen.findByLabelText("Code from the player's phone", undefined, { timeout: 5000 }), '111111')
    await user.click(screen.getByRole('button', { name: 'Check code' }))
    // 18:45 UTC is 19:45 in Tunis.
    expect(await screen.findByRole('alert')).toHaveTextContent('Too many wrong codes: code checks are paused until 19:45.')
  })

  it('pays a checked code with the code typed again and an Idempotency-Key', async () => {
    let paid: { ref: unknown; key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/office/counter/codes/:ref/pay', async ({ request, params }) => {
        paid = { ref: params.ref, key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return example('POST /office/counter/codes/{ref}/pay')
      }),
    )
    const user = userEvent.setup()
    renderOffice('AD-0142', '/admin/counter/code')
    await user.type(await screen.findByLabelText("Code from the player's phone", undefined, { timeout: 5000 }), '482 917')
    await user.click(screen.getByRole('button', { name: 'Check code' }))
    await user.click(await screen.findByRole('button', { name: 'Pay out 200.000 TND to Yassine' }))
    expect(await screen.findByText('Paid 200.000 TND to Yassine Mansouri')).toBeInTheDocument()
    expect(paid).toEqual({ ref: 'CC-21004', key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { code: '482 917' } })
  })

  it('tops up with an Idempotency-Key', async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/office/counter/top-ups', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return example('POST /office/counter/top-ups')
      }),
    )
    const user = userEvent.setup()
    renderOffice('AD-0142', '/admin/counter')
    await user.click(await screen.findByRole('button', { name: 'Top up 50.000 TND for Ines' }, { timeout: 5000 }))
    expect(await screen.findByText('Topped up 50.000 TND for Ines Gharbi')).toBeInTheDocument()
    expect(sent).toEqual({ key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { playerId: 'P-104871', amountMillimes: 50_000 } })
  })

  it('shows why a top-up was refused', async () => {
    server.use(
      http.post('/api/office/counter/top-ups', () =>
        HttpResponse.json({ code: 'LIMIT_REACHED', message: 'limit', details: { limit: 'DRAWER' } }, { status: 409 }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('AD-0142', '/admin/counter')
    await user.click(await screen.findByRole('button', { name: 'Top up 50.000 TND for Ines' }, { timeout: 5000 }))
    expect(await screen.findByRole('alert')).toHaveTextContent("There isn't enough cash in the drawer.")
  })

  it("lists only the movements of the counter's cash on Transfers", () => {
    const me = { id: '0142', name: 'Ariana Soghra' }
    const ines = { id: 'P-104871', name: 'Ines Gharbi' }
    const sa = { id: 'SA-01', name: 'Tunis North' }
    const row = (kind: string, from: typeof me, to: typeof me) =>
      counterRow({ at: '2026-10-17T10:00:00Z', type: 'CC', kind, ref: kind, from, to, by: me, amountMillimes: 5_000 }, me.id)
    expect(row('top_up', me, ines)).toMatchObject({ kind: 'topUp', who: 'Ines Gharbi', id: 'P-104871', cashIn: 5 })
    expect(row('withdrawal', ines, me)).toMatchObject({ kind: 'cashOut', who: 'Ines Gharbi', cashOut: 5 })
    expect(row('code_payout', ines, me)).toMatchObject({ kind: 'codeCashOut', who: 'Ines Gharbi', cashOut: 5 })
    expect(row('transfer', sa, me)).toMatchObject({ kind: 'received', who: 'SA-01 · Tunis North', id: '', cashIn: 5 })
    expect(row('take_back', me, sa)).toMatchObject({ kind: 'returned', cashOut: 5 })
    // A code asked for or released only moves the player's hold, not the drawer.
    expect(row('code_request', ines, ines)).toBeNull()
    expect(row('code_release', ines, ines)).toBeNull()
  })

  it('opens a player account with an ISO date of birth and an Idempotency-Key', async () => {
    let sent: { key: string | null; body: unknown } | undefined
    server.use(
      http.post('/api/office/players', async ({ request }) => {
        sent = { key: request.headers.get('Idempotency-Key'), body: await request.json() }
        return example('POST /office/players')
      }),
    )
    renderOffice('AD-0142', '/admin/create-player')
    fireEvent.change(await screen.findByLabelText('Full name', undefined, { timeout: 5000 }), { target: { value: 'Amine Ben Ali' } })
    fireEvent.change(screen.getByLabelText('Date of birth'), { target: { value: '12 / 03 / 1998' } })
    fireEvent.change(screen.getByLabelText('Mobile number'), { target: { value: '50 482 917' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create player and top up 20.000 TND' }))
    expect(await screen.findByText('Amine Ben Ali can sign in now · P-104872')).toBeInTheDocument()
    expect(sent).toEqual({
      key: expect.stringMatching(/^[0-9a-f-]{36}$/),
      body: { fullName: 'Amine Ben Ali', dob: '1998-03-12', mobile: '50 482 917', email: '', password: expect.any(String), firstTopUpMillimes: 20_000 },
    })
  })
})
