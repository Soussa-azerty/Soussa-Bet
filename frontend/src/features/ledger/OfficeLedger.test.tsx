import { fireEvent, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { periodRange } from '@/shared/lib/period'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

describe('office ledger', () => {
  it('asks the API for each filter, and exports the same filters from the server', async () => {
    const asked: URLSearchParams[] = []
    server.use(
      http.get('/api/office/ledger', ({ request }) => {
        asked.push(new URL(request.url).searchParams)
        return HttpResponse.json(examples['GET /office/ledger'].body)
      }),
    )
    renderOffice('OWNER', '/owner/ledger')
    // The contract's rows, seen from the owner: its transfer to SA-01 left the reserve.
    expect(await screen.findByText('TX-90413')).toBeTruthy()
    expect(screen.getByText(/Owner \(you\) → SA-01 · Tunis North/)).toBeTruthy()

    const { from, to } = periodRange('last14')
    expect(Object.fromEntries(asked.at(-1)!)).toEqual({ from, to })

    fireEvent.click(screen.getByRole('radio', { name: 'Passwords & sign-ins' }))
    await waitFor(() => expect(asked.at(-1)!.get('events')).toBe('PW,SI'))

    fireEvent.change(screen.getByLabelText('Search the ledger'), { target: { value: 'SA-02' } })
    await waitFor(() => expect(asked.at(-1)!.get('q')).toBe('SA-02'))

    fireEvent.change(screen.getByLabelText('Period'), { target: { value: 'allTime' } })
    await waitFor(() => expect(asked.at(-1)!.has('from')).toBe(false))
    const csv = screen.getByRole('link', { name: 'Export CSV' })
    const href = new URL(csv.getAttribute('href')!, 'https://office.example')
    expect(href.pathname).toBe('/api/office/ledger.csv')
    expect(Object.fromEntries(href.searchParams)).toEqual({ events: 'PW,SI', q: 'SA-02' })
    expect(csv.hasAttribute('download')).toBe(true)
  })

  it("shows a player's own holds as held and released, not as funds sent to themselves", async () => {
    const amira = { id: 'P-100001', name: 'Amira Ben Salah' }
    const row = (ref: string, kind: string, type: 'WD' | 'CC') => ({ at: '2026-10-17T10:00:00Z', type, kind, ref, from: amira, to: amira, by: amira, amountMillimes: 50_000 })
    server.use(
      http.get('/api/office/ledger', () =>
        HttpResponse.json({ rows: [row('WD-2', 'withdrawal', 'WD'), row('CC-1', 'code_request', 'CC'), row('CC-3', 'code_release', 'CC')] }),
      ),
    )
    renderOffice('OWNER', '/owner/ledger')
    const cells = async (ref: string) => (await screen.findByText(ref)).closest('tr')!.textContent!
    expect(await cells('WD-2')).toMatch(/Funds held.*P-100001 · Amira Ben Salah/)
    expect(screen.getByText('WD-2').closest('tr')!.lastElementChild!.textContent).toBe('50') // whole TND, no sign
    expect(await cells('CC-1')).toMatch(/Funds held/)
    expect(await cells('CC-3')).toMatch(/Hold released/)
    for (const ref of ['WD-2', 'CC-1', 'CC-3']) {
      expect(await cells(ref)).not.toMatch(/→|\+|Funds sent/)
    }
  })
})
