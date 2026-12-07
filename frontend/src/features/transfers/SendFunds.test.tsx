import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

describe('Send (owner)', () => {
  it('posts with an Idempotency-Key and shows the balances the API answers with', async () => {
    // A fake server with state: the reserve after a transfer is what the next send-context read returns.
    let balanceMillimes: number = examples['GET /office/send-context'].body.balanceMillimes
    const posted: Array<{ key: string | null; body: unknown }> = []
    server.use(
      http.get('/api/office/send-context', () => HttpResponse.json({ ...examples['GET /office/send-context'].body, balanceMillimes })),
      http.post('/api/office/transfers', async ({ request }) => {
        posted.push({ key: request.headers.get('Idempotency-Key'), body: await request.json() })
        balanceMillimes = 1_600_000_000
        return HttpResponse.json({ ref: 'TX-90413', balanceMillimes }, { status: 201 })
      }),
    )
    renderOffice('OWNER', '/owner/send?to=SA-02')
    expect(await screen.findAllByText(/1,850,000/)).not.toHaveLength(0)

    fireEvent.change(screen.getByLabelText('2 · Amount'), { target: { value: '250000' } })
    fireEvent.click(screen.getByRole('button', { name: /^Send .* to SA-02$/ }))

    expect(await screen.findByText('Recorded in the ledger · TX-90413')).toBeTruthy()
    expect(posted).toHaveLength(1)
    expect(posted[0]!.key).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
    expect(posted[0]!.body).toEqual({ toId: 'SA-02', amountMillimes: 250_000_000, note: '' })
    await waitFor(() => expect(screen.getAllByText(/1,600,000/)).not.toHaveLength(0))
  })

  it('reuses the key when the same transfer is retried, and shows an API refusal', async () => {
    const keys: Array<string | null> = []
    server.use(
      http.post('/api/office/transfers', ({ request }) => {
        keys.push(request.headers.get('Idempotency-Key'))
        return HttpResponse.json({ code: 'INTERNAL', message: 'x' }, { status: 503 })
      }),
    )
    renderOffice('OWNER', '/owner/send?to=SA-01')
    await screen.findAllByText(/1,850,000/)
    fireEvent.change(screen.getByLabelText('2 · Amount'), { target: { value: '1000' } })
    const submit = screen.getByRole('button', { name: /^Send .* to SA-01$/ })
    fireEvent.click(submit)
    await waitFor(() => expect(keys).toHaveLength(1))
    await waitFor(() => expect(submit).not.toBeDisabled())
    fireEvent.click(submit)
    await waitFor(() => expect(keys).toHaveLength(2))
    expect(keys[1]).toBe(keys[0])

    server.use(
      http.post('/api/office/transfers', () => HttpResponse.json({ code: 'INSUFFICIENT_FUNDS', message: 'x', details: { wallet: 'OWNER' } }, { status: 409 })),
    )
    fireEvent.change(screen.getByLabelText('2 · Amount'), { target: { value: '1001' } })
    fireEvent.click(screen.getByRole('button', { name: /^Send .* to SA-01$/ }))
    expect(await screen.findByText("There isn't enough money on this balance.")).toBeTruthy()
  })
})

describe('Send to anyone below (search)', () => {
  const ines = { id: 'P-104871', name: 'Ines Gharbi', role: 'player', status: 'active', balanceMillimes: 230_000 }
  const searching = () =>
    http.get('/api/office/recipients', ({ request }) =>
      HttpResponse.json({ recipients: new URL(request.url).searchParams.get('q') === 'Ine' ? [ines] : [] }),
    )

  it('finds a player anywhere below and sends to them', async () => {
    const posted: unknown[] = []
    server.use(
      searching(),
      http.post('/api/office/transfers', async ({ request }) => {
        posted.push(await request.json())
        return HttpResponse.json({ ref: 'TX-90414', balanceMillimes: 1_000_000 }, { status: 201 })
      }),
    )
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/send')
    await user.type(await screen.findByLabelText('Search anyone below you'), 'Ine')
    await user.click(await screen.findByRole('radio', { name: /P-104871 · Ines Gharbi/ }))
    fireEvent.change(screen.getByLabelText('2 · Amount'), { target: { value: '20' } })
    fireEvent.click(screen.getByRole('button', { name: /^Send .* to P-104871$/ }))
    expect(await screen.findByText('Recorded in the ledger · TX-90414')).toBeTruthy()
    expect(posted).toEqual([{ toId: 'P-104871', amountMillimes: 20_000, note: '' }])
  })

  it('turns take back off for someone not directly below', async () => {
    server.use(searching())
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/send')
    await user.type(await screen.findByLabelText('Search anyone below you'), 'Ine')
    await user.click(await screen.findByRole('radio', { name: /P-104871 · Ines Gharbi/ }))
    expect(screen.getByRole('radio', { name: 'Take back' })).toBeDisabled()
    expect(screen.getByText('Take back only works from the level directly below you.')).toBeInTheDocument()
  })

  it('says when nobody matches', async () => {
    server.use(searching())
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/send')
    await user.type(await screen.findByLabelText('Search anyone below you'), 'zzz')
    expect(await screen.findByText('Nobody below you matches.')).toBeInTheDocument()
  })
})
