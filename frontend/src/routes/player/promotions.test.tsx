import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

const week = (minorMillimes: number, majorMillimes: number) =>
  server.use(http.get('/api/casino/jackpot', () => HttpResponse.json({ minorMillimes, majorMillimes, wins: [] })))

// The user's ruling of 2026-12-07: only the daily cashback and the weekly jackpot, for now.
describe('promotions', () => {
  it.each(['', 'PL-1002'])('are the daily cashback and the weekly jackpot only, with nothing to claim or join (%s)', async (account) => {
    week(2_500_000, 7_500_000)
    renderOffice(account, '/promotions')
    const jackpot = await screen.findByRole('article', { name: 'Weekly jackpot' }, { timeout: 5000 })
    expect(await within(jackpot).findByText('10,000 TND')).toBeInTheDocument()
    expect(within(jackpot).getByRole('link', { name: 'Casino' })).toHaveAttribute('href', '/casino')
    expect(screen.getByRole('article', { name: 'Daily cashback' })).toBeInTheDocument()
    expect(screen.getAllByRole('article')).toHaveLength(2)
    expect(screen.queryByText(/^(Claim|Opt in)$/)).toBeNull()
  })

  it('say the jackpot is coming while there is none to win', async () => {
    week(0, 0)
    renderOffice('', '/promotions')
    const jackpot = await screen.findByRole('article', { name: 'Weekly jackpot' }, { timeout: 5000 })
    expect(within(jackpot).getByText('Coming soon')).toBeInTheDocument()
  })

  it('leave no welcome offer on Sports', async () => {
    renderOffice('', '/sports')
    expect(await screen.findByRole('heading', { name: 'Live now' }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.queryByText(/welcome offer|free bets/i)).toBeNull()
  })

  it('leave no bonus code on Deposit', async () => {
    renderOffice('PL-1002', '/wallet')
    expect(await screen.findByRole('button', { name: /^Deposit / }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.queryByLabelText(/bonus code/i)).toBeNull()
  })
})

describe('the bonus balance', () => {
  const wallet = examples['GET /wallet'].body
  it.each([
    [0, 0],
    [70_000, 1],
  ])('with %i millimes shows %i times: never hidden while the player holds some', async (bonusMillimes, times) => {
    server.use(http.get('/api/wallet', () => HttpResponse.json({ ...wallet, bonusMillimes })))
    renderOffice('PL-1002', '/wallet')
    await screen.findByText(/^Won this month/, undefined, { timeout: 5000 })
    expect(screen.queryAllByText('Bonus balance')).toHaveLength(times)
  })
})
