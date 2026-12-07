import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { beforeEach, describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

const [yassine] = examples['GET /office/accounts'].body.accounts
const amira = { ...yassine, id: 'P-100001', name: 'Amira Ben Salah' }
const request = (reference: string, createdAt: string) => ({ reference, createdAt, accountId: amira.id, name: amira.name })

describe('owner Accounts & passwords', () => {
  let waiting: ReturnType<typeof request>[]
  let sent: { id: unknown; body: Record<string, unknown> } | undefined
  beforeEach(() => {
    // Amira asked twice; she isn't on the list's first page, only a search finds her.
    waiting = [request('PW-0418', '2026-10-17T17:40:00Z'), request('PW-0420', '2026-10-17T18:05:00Z')]
    sent = undefined
    server.use(
      http.get('/api/office/password-reset-requests', () => HttpResponse.json({ items: waiting })),
      http.get('/api/office/accounts', ({ request }) =>
        HttpResponse.json({ accounts: new URL(request.url).searchParams.get('q') === amira.id ? [amira] : [yassine] }),
      ),
      http.post('/api/office/accounts/:id/password', async ({ request, params }) => {
        sent = { id: params.id, body: (await request.json()) as Record<string, unknown> }
        waiting = []
        return HttpResponse.json({ reference: 'PW-0421' })
      }),
    )
  })
  const openRequest = async () => {
    const title = await screen.findByRole('heading', { name: 'Waiting for a new password · 1' }, { timeout: 5000 })
    fireEvent.click(within(title.parentElement as HTMLElement).getByRole('button', { name: 'Reset password' }))
    await screen.findByRole('heading', { name: amira.name })
  }

  it('lists an account waiting for a new password once, and texts it the one the owner sets', async () => {
    renderOffice('OWNER', '/owner/accounts')
    await openRequest()
    expect(screen.getByLabelText('Text the new password to them')).toBeChecked()
    fireEvent.click(screen.getByRole('button', { name: 'Set new password' }))

    expect(await screen.findByText(`New password set for ${amira.name}`)).toBeTruthy()
    expect(sent).toMatchObject({ id: amira.id, body: { sendSms: true } })
    await waitFor(() => expect(screen.queryByText(/Waiting for a new password/)).toBeNull())
  })

  it('texts nothing to an account that did not ask, unless the owner ticks it', async () => {
    renderOffice('OWNER', '/owner/accounts')
    await screen.findByRole('heading', { name: yassine.name }, { timeout: 5000 })
    expect(screen.getByLabelText('Text the new password to them')).not.toBeChecked()
    fireEvent.click(screen.getByRole('button', { name: 'Set new password' }))
    await waitFor(() => expect(sent).toMatchObject({ id: yassine.id, body: { sendSms: false } }))
  })

  it('never swaps the chosen account for another one when a search hides it', async () => {
    renderOffice('OWNER', '/owner/accounts')
    await openRequest()
    fireEvent.change(screen.getByLabelText('Search accounts'), { target: { value: 'Yassine' } })
    await screen.findByText(`Player · ${yassine.id}`)
    expect(screen.queryByRole('button', { name: 'Set new password' })).toBeNull()
  })

  it('says why when the mobile has had too many messages today', async () => {
    server.use(
      http.post('/api/office/accounts/:id/password', () =>
        HttpResponse.json({ code: 'LIMIT_REACHED', message: 'x', details: { limit: 'SMS_CAP' } }, { status: 409 }),
      ),
    )
    renderOffice('OWNER', '/owner/accounts')
    await openRequest()
    fireEvent.click(screen.getByRole('button', { name: 'Set new password' }))
    expect(await screen.findByText('This mobile has had too many messages today. Try again tomorrow.')).toBeTruthy()
  })

  it('shows on the overview how many are waiting', async () => {
    renderOffice('OWNER', '/owner')
    expect(await screen.findByText('Waiting for a new password: 1', {}, { timeout: 5000 })).toBeTruthy()
  })
})
