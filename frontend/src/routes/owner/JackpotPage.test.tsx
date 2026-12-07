import { fireEvent, screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

// The owner's weekly jackpot (casino extras, piece 3): the weeks from GET /office/jackpot, a week saved with POST.
const saved = {
  startsAt: '2026-11-29T18:00:00Z',
  endsAt: '2026-12-06T18:00:00Z',
  stakeShareBP: 100,
  drops: [
    { tier: 'minor', amountMillimes: 2_000_000, currentMillimes: 2_000_000 },
    { tier: 'major', amountMillimes: 8_000_000, currentMillimes: 8_000_000 },
  ],
}

describe('owner Jackpot', () => {
  it('saves the stake share in basis points, and refuses one above 10% before asking', async () => {
    const sent: unknown[] = []
    server.use(
      http.post('/api/office/jackpot', async ({ request }) => {
        sent.push(await request.json())
        return HttpResponse.json(saved, { status: 201 })
      }),
    )
    renderOffice('OWNER', '/owner/jackpot')
    await screen.findByRole('region', { name: 'This week' }, { timeout: 5000 })
    fireEvent.change(screen.getByLabelText('Total for the week'), { target: { value: '10000' } })
    expect(screen.getByLabelText('Stake share (%)')).toHaveValue(10)
    fireEvent.change(screen.getByLabelText('Stake share (%)'), { target: { value: '10.01' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save the week' }))
    expect(screen.getByText('Enter a share from 0 to 10, with up to 2 decimals.')).toBeInTheDocument()
    expect(sent).toHaveLength(0)
    fireEvent.change(screen.getByLabelText('Stake share (%)'), { target: { value: '1.25' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save the week' }))
    expect(await screen.findByText(/^Week saved: /)).toBeInTheDocument()
    expect(sent).toEqual([{ totalMillimes: 10_000_000, minorPercent: 25, stakeShareBP: 125 }])
  })

  it('shows the running week and who won the past ones', async () => {
    renderOffice('OWNER', '/owner/jackpot')
    const current = await screen.findByRole('region', { name: 'This week' }, { timeout: 5000 })
    // Each tier's amount now, grown with its share of the stakes (piece B), and where it started.
    expect(within(current).getByText('2,512.500 TND')).toBeInTheDocument()
    expect(within(current).getByText('7,537.500 TND')).toBeInTheDocument()
    expect(within(current).getByText('Not won yet · started at 2,500 TND')).toBeInTheDocument()
    expect(within(current).getByText(/Stake share 1\.00%/)).toBeInTheDocument()
    const past = screen.getByRole('region', { name: 'Past weeks' })
    expect(within(past).getByText(/^Won by PL-1001 on Bulldog Bonanza/)).toBeInTheDocument()
    expect(within(past).getByText(/^Won by PL-1007 on Mega Bone/)).toBeInTheDocument()
  })

  it('saves a week split by the Minor share, with an Idempotency-Key', async () => {
    const sent: Array<{ body: unknown; key: string | null }> = []
    server.use(
      http.post('/api/office/jackpot', async ({ request }) => {
        sent.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') })
        return HttpResponse.json(saved, { status: 201 })
      }),
    )
    renderOffice('OWNER', '/owner/jackpot')
    await screen.findByRole('region', { name: 'This week' }, { timeout: 5000 })
    fireEvent.change(screen.getByLabelText('Total for the week'), { target: { value: '10000' } })
    fireEvent.change(screen.getByLabelText('Minor share (%)'), { target: { value: '20' } })
    expect(screen.getByText('Minor 2,000 TND · Major 8,000 TND')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Save the week' }))
    expect(await screen.findByText(/^Week saved: /)).toBeInTheDocument()
    expect(sent).toHaveLength(1)
    expect(sent[0]!.body).toEqual({ totalMillimes: 10_000_000, minorPercent: 20, stakeShareBP: 1000 })
    expect(sent[0]!.key).toMatch(/^[0-9a-f-]{36}$/)
  })

  it('says when the next week is already saved, and refuses a share outside 1–99 before asking', async () => {
    let asked = 0
    server.use(
      http.post('/api/office/jackpot', () => {
        asked++
        return HttpResponse.json({ code: 'CONFLICT', message: 'x', details: { reason: 'NEXT_SAVED' } }, { status: 409 })
      }),
    )
    renderOffice('OWNER', '/owner/jackpot')
    await screen.findByRole('region', { name: 'This week' }, { timeout: 5000 })
    fireEvent.change(screen.getByLabelText('Total for the week'), { target: { value: '10000' } })
    fireEvent.change(screen.getByLabelText('Minor share (%)'), { target: { value: '100' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save the week' }))
    expect(screen.getByText('Enter a share from 1 to 99.')).toBeInTheDocument()
    expect(asked).toBe(0)
    fireEvent.change(screen.getByLabelText('Minor share (%)'), { target: { value: '25' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save the week' }))
    expect(await screen.findByText('The next week is already saved. Save another once it starts.')).toBeInTheDocument()
  })
})
