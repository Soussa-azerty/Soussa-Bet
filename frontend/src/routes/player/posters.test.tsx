import { screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderOffice } from '@/test/renderOffice'

// The posters (casino extras, piece 5): Home's banner strips, the user's images with the Derja lines laid over them as
// real text; and the casino jackpot banner's own image. Here every image exists but the live strip.
vi.mock('@/shared/posters', () => ({ posterUrl: (name: string) => (name === 'live' ? undefined : `/posters/${name}.webp`) }))

describe('posters', () => {
  it('shows a strip per image on Home, its Derja lines in both scripts, its button and 18+', async () => {
    renderOffice('', '/')
    const row = await screen.findByRole('region', { name: 'Highlights' }, { timeout: 5000 })
    await vi.waitFor(() => expect(within(row).getAllByRole('listitem')).toHaveLength(3))
    const home = within(row).getAllByRole('listitem')[0]!
    expect(within(home).getByText('مرحبا بيك! العب و ربّح')).toHaveAttribute('lang', 'aeb')
    expect(within(home).getByText('Mar7ba bik! El3eb w rabba7')).toHaveAttribute('lang', 'aeb-Latn')
    expect(within(home).getByRole('link', { name: 'Join now' })).toHaveAttribute('href', '/signup')
    expect(within(home).getByText('18+')).toBeInTheDocument()
    expect(home.querySelector('img')).toHaveAttribute('src', '/posters/home.webp')
    expect(within(row).queryByText('Ettawla 7adhra, ija el3eb')).toBeNull()
    // A dot per strip in place of a scrollbar, the first marked as shown.
    expect(within(row).getByRole('button', { name: 'Show banner 1 of 3' })).toHaveAttribute('aria-current', 'true')
    expect(within(row).getByRole('button', { name: 'Show banner 3 of 3' })).toHaveAttribute('aria-current', 'false')
  })

  it('leaves the join strip out for a signed-in player', async () => {
    renderOffice('PL-1002', '/')
    const row = await screen.findByRole('region', { name: 'Highlights' }, { timeout: 5000 })
    // Signed in: the balance shows once the session is in; the join strip never does.
    await screen.findAllByText(/1,250\.000/, undefined, { timeout: 5000 })
    expect(within(row).getAllByRole('listitem')).toHaveLength(2)
    expect(within(row).queryByRole('link', { name: 'Join now' })).toBeNull()
  })

  // Sports and Casino lead with their own strip; the sports strip's "Bet now" would only reload Sports, so it's dropped there.
  it.each([
    ['/sports', 'Rahen 3la ferkek w 3ich el match', null],
    ['/casino', 'El jackpot yestanna fik', 'Claim coins'],
  ])('shows the strips on %s, its own first', async (path, words, button) => {
    renderOffice('', path)
    const row = await screen.findByRole('region', { name: 'Highlights' }, { timeout: 5000 })
    await vi.waitFor(() => expect(within(row).getAllByRole('listitem')).toHaveLength(3))
    const own = within(row).getAllByRole('listitem')[0]!
    expect(within(own).getByText(words)).toBeInTheDocument()
    expect(within(own).queryByRole('link')?.textContent ?? null).toBe(button)
    expect(within(own).getByText('18+')).toBeInTheDocument()
  })

  it('puts its own image, not the casino strip, behind the jackpot banner', async () => {
    renderOffice('', '/casino')
    const featured = await screen.findByRole('region', { name: 'Featured' }, { timeout: 5000 })
    expect(featured.querySelector('img[src="/posters/casino-jackpot.webp"]')).not.toBeNull()
    expect(featured.querySelector('img[src="/posters/casino.webp"]')).toBeNull()
  })
})
