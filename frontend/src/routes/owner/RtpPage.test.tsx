import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { http, HttpResponse } from 'msw'
import { afterAll, afterEach, describe, expect, it } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import i18n from '@/i18n'
import { examples } from '@/mocks/examples.gen'
import { periodRange } from '@/shared/lib/period'
import { server } from '@/test/server'
import RtpPage from './RtpPage'

const renderPage = () =>
  render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter>
        <RtpPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )

describe('owner RTP page', () => {
  afterEach(cleanup)
  afterAll(() => i18n.changeLanguage('en'))

  it.each(['en', 'fr', 'ar'])('renders with every string translated in %s', async (language) => {
    await i18n.changeLanguage(language)
    renderPage()
    // A missing key renders as its path ("owner.rtp.floor"); a missing value leaves "{{n}}".
    expect(document.body.textContent).not.toMatch(/\{\{|\b(?:owner|backOffice)\.[a-z]/)
  })

  it("pulls a game's choice to the nearest certified variant inside a lowered ceiling", async () => {
    await i18n.changeLanguage('en')
    renderPage()
    const crash = await screen.findByRole('combobox', { name: 'Crash Kennel RTP' }, { timeout: 5000 })
    const ceiling = screen.getByLabelText('Ceiling (%)')
    fireEvent.change(ceiling, { target: { value: '95' } })
    fireEvent.blur(ceiling)
    // Crash Kennel's 96.00% can't sit above the new 95.00% ceiling: 94.00% is its nearest variant below; the read-only
    // live table keeps the aggregator's 97.30%.
    expect(crash).toHaveValue('9400')
    expect(within(screen.getByRole('combobox', { name: 'Blackjack VIP RTP' })).getByRole('option', { selected: true })).toHaveTextContent('97.30%')
    // The ceiling itself, the network target (96 → 95) and Crash Kennel.
    expect(screen.getByRole('button', { name: 'Apply changes (3)' })).toBeTruthy()
  })

  it("shows the last 30 days' real return of the casino and live casino, and the saves as the change log", async () => {
    await i18n.changeLanguage('en')
    const play = (stakes: number, wins: number) => ({ stakesMillimes: stakes, winsMillimes: wins, ggrMillimes: stakes - wins, rounds: 10 })
    let asked: Record<string, string> = {}
    server.use(
      http.get('/api/office/reports/gaming', ({ request }) => {
        asked = Object.fromEntries(new URL(request.url).searchParams)
        return HttpResponse.json({
          ...examples['GET /office/reports/gaming'].body,
          products: [
            { product: 'sports', ...play(50_000_000, 10_000_000) },
            { product: 'casino', ...play(100_000_000, 93_210_000) },
            { product: 'liveCasino', ...play(20_000_000, 19_000_000) },
            { product: 'jackpot', ...play(0, 5_000_000) },
          ],
          games: [{ product: 'casino', game: 'crash-kennel', title: 'Crash Kennel', ...play(40_000_000, 38_868_000) }],
        })
      }),
    )
    renderPage()
    const tile = (name: string) => screen.getByText(name).parentElement!
    // (93,210 + 19,000) / (100,000 + 20,000) TND: sports and the jackpot's prizes left out.
    expect(await within(tile('Realized RTP')).findByText('93.51%', {}, { timeout: 5000 })).toBeTruthy()
    expect(within(tile('Wagered')).getByText('120,000')).toBeTruthy()
    expect(asked).toEqual(periodRange('last30'))
    expect(screen.getByText('Realized 93.51%')).toBeTruthy()
    expect((await screen.findByRole('combobox', { name: 'Crash Kennel RTP' })).closest('tr')!.textContent).toMatch(/97\.17%/)
    expect(screen.getByRole('combobox', { name: 'Bulldog Bonanza RTP' }).closest('tr')!.textContent).not.toMatch(/In band|Off band/)

    // The contract's two saves: the network target 95 → 96 with 2-step approval turned on, and Bulldog Bonanza's own
    // choice before it.
    const log = screen.getByRole('table', { name: 'RTP change log' })
    const rows = within(log).getAllByRole('row').slice(1)
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringMatching(/Changed.*Network-wide.*Target 95\.00% → 96\.00%/),
      expect.stringMatching(/2-step.*2-step approval on/),
      expect.stringMatching(/Override.*Bulldog Bonanza.*Override 95\.00% → 94\.00%/),
    ])
    expect(document.body.textContent).not.toMatch(/RT-9|Penalty Shootout/)
  })

  it("logs the section's first save, which has no values before it, from the network target", async () => {
    await i18n.changeLanguage('en')
    const rtp = examples['GET /office/rtp'].body
    server.use(
      http.get('/api/office/rtp', () =>
        HttpResponse.json({ ...rtp, history: [{ version: 1, at: '2026-10-01T08:00:00Z', after: { floorBP: 9200, ceilingBP: 9800, targetBP: 9600, overrides: { 'bulldog-bonanza': 9400 } } }] }),
      ),
    )
    renderPage()
    const log = await screen.findByRole('table', { name: 'RTP change log' })
    await within(log).findByText('v1', {}, { timeout: 5000 })
    const rows = within(log).getAllByRole('row').slice(1)
    expect(rows.map((r) => r.textContent)).toEqual([expect.stringMatching(/Override.*Bulldog Bonanza.*Override 96\.00% → 94\.00%.*v1/)])
  })

  it('saves a guardrail change alone, asking the authenticator code while 2-step approval is on', async () => {
    await i18n.changeLanguage('en')
    const sent: Record<string, unknown>[] = []
    server.use(
      http.put('/api/office/rtp', async ({ request }) => {
        sent.push((await request.json()) as Record<string, unknown>)
        return sent.length === 1
          ? HttpResponse.json({ code: 'FORBIDDEN', message: 'no', details: { reason: 'TOTP_INVALID' } }, { status: 403 })
          : HttpResponse.json(examples['PUT /office/rtp'].body)
      }),
    )
    renderPage()
    await screen.findByRole('combobox', { name: 'Crash Kennel RTP' }, { timeout: 5000 })
    expect(screen.queryByRole('button', { name: 'Super admins can adjust' })).toBeNull() // only the owner adjusts RTP
    const floor = screen.getByLabelText('Floor (%)')
    fireEvent.change(floor, { target: { value: '93' } })
    fireEvent.blur(floor)
    const apply = screen.getByRole('button', { name: 'Apply changes (1)' })

    fireEvent.click(apply)
    expect(await screen.findByText('Enter all 6 digits of the code.')).toBeTruthy()
    expect(sent).toHaveLength(0)

    fireEvent.change(screen.getByLabelText('Digit 1'), { target: { value: '111111' } })
    fireEvent.click(apply)
    expect(await screen.findByText("That code isn't right.")).toBeTruthy()
    fireEvent.change(screen.getByLabelText('Digit 1'), { target: { value: '123456' } })
    fireEvent.click(screen.getByRole('button', { name: 'Apply changes (1)' }))
    await waitFor(() => expect(sent).toHaveLength(2))
    expect(sent[1]).toMatchObject({ floorBP: 9300, ceilingBP: 9800, twoStep: true, totpCode: '123456' })
  })

  it('says changes go live right away, and offers no cooldown', async () => {
    await i18n.changeLanguage('en')
    renderPage()
    await screen.findByRole('combobox', { name: 'Crash Kennel RTP' }, { timeout: 5000 })
    expect(screen.getByText(/^Goes live right away\./)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /\d+ min/ })).toBeNull()
    expect(screen.queryByText(/-minute cooldown/)).toBeNull()
  })

  it('logs guardrail, cooldown and 2-step changes', async () => {
    await i18n.changeLanguage('en')
    const was = { floorBP: 9200, ceilingBP: 9800, targetBP: 9600, cooldownMinutes: 10 }
    server.use(
      http.get('/api/office/rtp', () =>
        HttpResponse.json({
          ...examples['GET /office/rtp'].body,
          history: [{ version: 7, at: '2026-11-01T08:00:00Z', before: was, after: { ...was, floorBP: 9300, cooldownMinutes: 30, twoStep: true } }],
        }),
      ),
    )
    renderPage()
    const log = await screen.findByRole('table', { name: 'RTP change log' })
    await within(log).findAllByText('v7', {}, { timeout: 5000 })
    const rows = within(log).getAllByRole('row').slice(1).map((r) => r.textContent)
    expect(rows).toEqual([
      expect.stringMatching(/Floor 92\.00% → 93\.00%.*\+1\.00 pts/),
      expect.stringMatching(/Cooldown 10 → 30 min.*—$/),
      expect.stringMatching(/2-step approval on.*—$/),
    ])
  })

  it('shows no realized return before anything was staked', async () => {
    await i18n.changeLanguage('en')
    const none = { stakesMillimes: 0, winsMillimes: 0, ggrMillimes: 0, rounds: 0 }
    server.use(
      http.get('/api/office/reports/gaming', () =>
        HttpResponse.json({ ...examples['GET /office/reports/gaming'].body, products: (['sports', 'casino', 'liveCasino', 'jackpot'] as const).map((product) => ({ product, ...none })), games: [] }),
      ),
    )
    renderPage()
    expect(await within(screen.getByText('Realized RTP').parentElement!).findByText('—', {}, { timeout: 5000 })).toBeTruthy()
    expect(within(screen.getByText('Wagered').parentElement!).getByText('0')).toBeTruthy()
    expect(screen.getByText('Realized —')).toBeTruthy()
    expect(document.body.textContent).not.toMatch(/NaN|Infinity/)
  })

  it('labels the slider by value when the guardrails are wide and the floor is fractional', async () => {
    await i18n.changeLanguage('en')
    renderPage()
    const floor = screen.getByLabelText('Floor (%)')
    fireEvent.change(floor, { target: { value: '80.5' } })
    fireEvent.blur(floor)
    // 80.50–98.00 thins to steps of 5; 90 sits (90 − 80.5) / 17.5 of the way along.
    expect(screen.queryByText('81.00')).toBeNull()
    expect(['85.00', '90.00', '95.00'].every((v) => screen.queryByText(v))).toBe(true)
    expect(parseFloat(screen.getByText('90.00').style.insetInlineStart)).toBeCloseTo(54.29, 1)
  })
})
