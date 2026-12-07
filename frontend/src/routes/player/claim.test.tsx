import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderOffice } from '@/test/renderOffice'

// Piece A of the 2026-12-05 refresh: the flyers' buttons send a visitor to sign-up and a player elsewhere.
const signedIn = () => screen.findAllByText(/1,250\.000/, undefined, { timeout: 5000 })
const signupLinks = () => screen.queryAllByRole('link').filter((a) => a.getAttribute('href') === '/signup')

describe('the flyers', () => {
  it('the live casino flyer: Join to play for a visitor', async () => {
    renderOffice('', '/live-casino')
    expect(await screen.findByRole('link', { name: 'Join to play' }, { timeout: 5000 })).toHaveAttribute('href', '/signup')
  })

  it('the live casino flyer: Play now for a player, never sign-up', async () => {
    renderOffice('PL-1002', '/live-casino')
    await signedIn()
    expect(screen.getByRole('link', { name: 'Play now' })).toHaveAttribute('href', '#live-now')
    expect(signupLinks()).toEqual([])
  })

  it('live casino has the new flyer and no latest results', async () => {
    renderOffice('', '/live-casino')
    expect(await screen.findByRole('heading', { name: 'Your seat is waiting' }, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'All live tables' })).toHaveAttribute('href', '#live-now')
    expect(screen.queryByRole('table')).toBeNull()
    expect(screen.queryByText('Latest results')).toBeNull()
  })

  it('the footer shows the logo and the monthly maximum winnings', async () => {
    renderOffice('', '/')
    const footer = await screen.findByRole('contentinfo', undefined, { timeout: 5000 })
    expect(footer).toHaveTextContent(/Maximum winnings: 100,000(\.000)? TND per month across all products\./)
    expect(within(footer).getByRole('link', { name: /SoussaBet|home/i })).toHaveAttribute('href', '/')
  })

  it.each(['/sports', '/my-bets'])('Stay in control sits at the bottom of %s, outside the side column', async (path) => {
    renderOffice('PL-1002', path)
    const card = await screen.findByRole('region', { name: 'Stay in control' }, { timeout: 5000 })
    expect(card.closest('aside')).toBeNull()
    expect(within(card).getByRole('link', { name: 'Safer gambling tools' })).toHaveAttribute('href', '/account/safer-gambling')
  })

  it('the casino flyer claims coins on Promotions', async () => {
    renderOffice('', '/casino')
    expect(await screen.findByRole('link', { name: 'Claim coins' }, { timeout: 5000 })).toHaveAttribute('href', '/promotions')
    expect(screen.queryByText('Play jackpot games')).toBeNull()
  })
})
