import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { periodRange } from '@/shared/lib/period'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

// The reports upgrade (casino extras, piece 6): the period in the URL with custom dates, the gaming report's split by
// product and game, its trend, the change against the previous period, the game report and the pages every role gets.
const asked = () => {
  const seen: Array<Record<string, string>> = []
  server.use(
    http.get('/api/office/reports/gaming', ({ request }) => {
      seen.push(Object.fromEntries(new URL(request.url).searchParams))
      return HttpResponse.json(examples['GET /office/reports/gaming'].body)
    }),
  )
  return seen
}

describe('reports', () => {
  it("gives the owner a gaming report split by product and game, with its trend and the previous period's change", async () => {
    const seen = asked()
    renderOffice('OWNER', '/owner/gaming')
    const products = await screen.findByRole('region', { name: 'By product' }, { timeout: 5000 })
    const casino = within(products).getByRole('heading', { name: 'Casino' }).closest('li')!
    expect(within(casino).getByText('98,400')).toBeInTheDocument()
    expect(within(products).getByRole('heading', { name: 'Jackpot prizes' })).toBeInTheDocument()

    const games = screen.getByRole('region', { name: 'By game' })
    expect(within(games).getByRole('link', { name: 'Bulldog Bonanza' })).toHaveAttribute('href', expect.stringMatching(/^\/owner\/gaming\/bulldog-bonanza/))

    const trend = screen.getByRole('region', { name: 'Trend' })
    for (const name of ['Profit', 'Stakes', 'Wins']) expect(within(trend).getAllByText(name).length).toBeGreaterThan(0)
    expect(within(trend).getByRole('table')).toBeInTheDocument()

    // The same report for the 14 days before: the tiles' change.
    const { from } = periodRange('last14')
    await waitFor(() => expect(seen.some((q) => q.to === new Date(Date.parse(from!) - 86_400_000).toISOString().slice(0, 10))).toBe(true))
    expect((await screen.findAllByText('vs previous period')).length).toBeGreaterThan(0)
  })

  it('picks custom dates, kept in the URL, and refuses an end before the start', async () => {
    const seen = asked()
    renderOffice('SA-01', '/super-admin/gaming')
    await screen.findByRole('region', { name: 'By product' }, { timeout: 5000 })
    fireEvent.change(screen.getByLabelText('Period'), { target: { value: 'custom' } })
    const from = screen.getByLabelText('From')
    const to = screen.getByLabelText('To')
    fireEvent.change(from, { target: { value: '2026-10-10' } })
    fireEvent.change(to, { target: { value: '2026-10-01' } })
    expect(screen.getByText('The end date comes before the start date')).toBeInTheDocument()
    expect(seen.some((q) => q.to === '2026-10-01')).toBe(false)
    fireEvent.change(to, { target: { value: '2026-10-12' } })
    await waitFor(() => expect(seen.some((q) => q.from === '2026-10-10' && q.to === '2026-10-12')).toBe(true))
    expect(screen.queryByText('The end date comes before the start date')).toBeNull()
  })

  it("opens a game's report from its link, over the same period", async () => {
    renderOffice('SA-01', '/super-admin/gaming/bulldog-bonanza?from=2026-10-16&to=2026-10-17')
    expect(await screen.findByRole('heading', { name: 'Bulldog Bonanza' }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.getAllByText('60,200').length).toBeGreaterThan(0)
    expect(screen.getByRole('row', { name: /SA-01 · Tunis North/ })).toBeInTheDocument()
  })

  it('gives the owner the transfer report', async () => {
    renderOffice('OWNER', '/owner/transfers')
    expect(await screen.findByRole('heading', { name: 'Transfer report', level: 1 }, { timeout: 5000 })).toBeInTheDocument()
  })

  it('gives the counter its own ledger', async () => {
    renderOffice('AD-0142', '/admin/ledger')
    expect(await screen.findByRole('heading', { name: 'Ledger', level: 1 }, { timeout: 5000 })).toBeInTheDocument()
  })
})
