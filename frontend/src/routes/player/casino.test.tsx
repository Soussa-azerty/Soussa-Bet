import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it, vi } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

// The casino on the API (plan Task 10.8): the lobby, live casino, game page and game history; the owner's RTP page.
const game = (slug: string, title: string, kind: string, more: object = {}) => ({ slug, title, provider: 'Test Studio', kind, featured: false, rtpBP: 9600, ...more })
const problem = (status: number, code: string) => HttpResponse.json({ code, message: code }, { status })

describe('casino on the API', () => {
  it('lists the API catalogue and sends the search to the API', async () => {
    const asked: URLSearchParams[] = []
    server.use(
      http.get('/api/games', ({ request }) => {
        const q = new URL(request.url).searchParams
        asked.push(q)
        const items = [game('alpha-slot', 'Alpha Slot', 'slots'), game('beta-crash', 'Beta Crash', 'crash'), game('gamma-live', 'Gamma Live', 'live', { category: 'roulette' })]
        return HttpResponse.json({ items: items.filter((g) => g.title.toLowerCase().includes((q.get('q') ?? '').toLowerCase())) })
      }),
    )
    const user = userEvent.setup()
    renderOffice('', '/casino')
    const popular = await screen.findByRole('region', { name: 'Popular now' }, { timeout: 5000 })
    expect(await within(popular).findByRole('link', { name: 'Alpha Slot' })).toBeInTheDocument()
    // One request for the whole page: the grid and the provider list share it.
    expect(asked).toHaveLength(1)
    // Live tables have their own section, not the casino grid.
    expect(within(popular).queryByRole('link', { name: 'Gamma Live' })).toBeNull()
    await user.click(screen.getByRole('radio', { name: /^Crash/ }))
    expect(within(popular).queryByRole('link', { name: 'Alpha Slot' })).toBeNull()
    expect(within(popular).getByRole('link', { name: 'Beta Crash' })).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: /^Lobby/ }))
    await user.type(screen.getAllByRole('searchbox', { name: 'Search games' })[0]!, 'alp')
    await vi.waitFor(() => expect(asked.at(-1)?.get('q')).toBe('alp'))
    await vi.waitFor(() => expect(within(popular).queryByRole('link', { name: 'Beta Crash' })).toBeNull())
    // The search waits for the typing to stop: one request, not one per letter.
    expect(asked.filter((q) => q.has('q'))).toHaveLength(1)
  })

  it("shows this week's jackpot from the API", async () => {
    renderOffice('', '/casino')
    const featured = await screen.findByRole('region', { name: 'Featured' }, { timeout: 5000 })
    // Minor and Major still to win, together, in whole dinars (piece B); the cards carry each tier.
    expect(await within(featured).findByRole('heading', { name: '2,512 TND' })).toBeInTheDocument()
    expect(within(featured).queryByText(/^Minor · /)).toBeNull()
  })

  it('flips a jackpot card to show who won it (piece B)', async () => {
    server.use(
      http.get('/api/casino/jackpot', () =>
        HttpResponse.json({ minorMillimes: 31_000, majorMillimes: 0, wins: [{ tier: 'major', name: 'Yassine M.', wonAt: '2026-12-02T20:41:00Z', paidMillimes: 410_000 }] }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('', '/casino')
    const featured = await screen.findByRole('region', { name: 'Featured' }, { timeout: 5000 })
    expect(await within(featured).findByRole('heading', { name: '31 TND' })).toBeInTheDocument()
    const major = within(featured).getByRole('button', { name: /^Major/ })
    expect(major).toHaveAttribute('aria-pressed', 'false')
    expect(major).toHaveAccessibleName(/Won · 410\.000 TND/)
    expect(major).not.toHaveAccessibleName(/Yassine/)
    await user.click(major)
    expect(major).toHaveAttribute('aria-pressed', 'true')
    expect(major).toHaveAccessibleName(/Won by Yassine M\./)
    const minor = within(featured).getByRole('button', { name: /^Minor/ })
    // The front counts up to the amount now.
    await waitFor(() => expect(minor).toHaveAccessibleName(/31\.000 TND/), { timeout: 3000 })
    await user.click(minor)
    expect(minor).toHaveAccessibleName(/Not won yet this week/)
  })

  it('opens the lobby with the most-played games and their biggest wins (piece 4)', async () => {
    renderOffice('', '/casino')
    const row = await screen.findByRole('region', { name: 'Most played' }, { timeout: 5000 })
    const items = within(row).getAllByRole('listitem')
    expect(items.map((li) => within(li).getAllByRole('link')[0]!.getAttribute('aria-label'))).toEqual(['Bulldog Bonanza', 'Crash Kennel', 'Mega Bone'])
    expect(within(items[0]!).getByText('Biggest win: 412.500 TND')).toBeInTheDocument()
  })

  it('leaves the most-played row out until anything is played', async () => {
    server.use(http.get('/api/games/top', () => HttpResponse.json({ items: [] })))
    renderOffice('', '/casino')
    await screen.findByRole('region', { name: 'Popular now' }, { timeout: 5000 })
    expect(screen.queryByRole('region', { name: 'Most played' })).toBeNull()
  })

  it('says the jackpot is coming when no week runs, or both tiers are won', async () => {
    server.use(http.get('/api/casino/jackpot', () => HttpResponse.json({ minorMillimes: 0, majorMillimes: 0, wins: [] })))
    renderOffice('', '/casino')
    const featured = await screen.findByRole('region', { name: 'Featured' }, { timeout: 5000 })
    expect(await within(featured).findByRole('heading', { name: 'Coming soon' })).toBeInTheDocument()
    // No week and no winner: no cards to flip.
    expect(within(featured).queryByRole('button', { name: /^(Minor|Major)/ })).toBeNull()
    // Nothing is left to drop this week: the line mustn't promise drops.
    expect(within(featured).queryByText(/drop at random this week|Drops on any real-money casino stake/)).not.toBeInTheDocument()
    expect(within(featured).getAllByText('Minor and Major are back with the next weekly jackpot.')).not.toHaveLength(0)
  })

  it("says why a game couldn't be loaded", async () => {
    server.use(http.get('/api/games/:slug', () => problem(500, 'INTERNAL')))
    renderOffice('', '/games/bulldog-bonanza')
    expect(await screen.findByText('Something went wrong on our side. Try again.', {}, { timeout: 5000 })).toBeInTheDocument()
  })

  it("waits for a player's session before asking them to log in", async () => {
    const session = examples['GET /session'].body
    server.use(
      http.get('/api/session', async () => {
        await new Promise((resolve) => setTimeout(resolve, 600))
        return HttpResponse.json(session as never)
      }),
      http.post('/api/games/:slug/launch', () => HttpResponse.json({ url: '/api/dev/games/fake-bulldog-bonanza?mode=real' })),
    )
    renderOffice('PL-1002', '/games/bulldog-bonanza')
    await screen.findAllByRole('heading', { name: 'Bulldog Bonanza' }, { timeout: 5000 })
    expect(screen.queryByText('Log in to play, for real money or in demo.')).toBeNull()
    expect(await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })).toHaveAttribute('src', '/api/dev/games/fake-bulldog-bonanza?mode=real')
  })

  it('asks the API for the live tables', async () => {
    let kind: string | null = null
    server.use(
      http.get('/api/games', ({ request }) => {
        kind = new URL(request.url).searchParams.get('kind')
        return HttpResponse.json({ items: [game('gamma-live', 'Gamma Live', 'live', { category: 'roulette', minMillimes: 500, maxMillimes: 2_000_000 })] })
      }),
    )
    renderOffice('', '/live-casino')
    expect(await screen.findByRole('link', { name: 'Play Gamma Live' }, { timeout: 5000 })).toBeInTheDocument()
    expect(kind).toBe('live')
  })

  it('shows no dealer, player count or results the API did not send', async () => {
    server.use(
      http.get('/api/games', () => HttpResponse.json({ items: [game('bulldog-roulette', 'Bulldog Roulette', 'live', { category: 'roulette', minMillimes: 500, maxMillimes: 2_000_000 })] })),
    )
    renderOffice('', '/live-casino')
    const table = (await screen.findByRole('link', { name: 'Play Bulldog Roulette' }, { timeout: 5000 })).closest('article')!
    expect(table).toHaveTextContent(/^LiveBulldog Roulette0\.500 – 2,000 TND$/)
  })

  it("opens the game in the provider's frame, for real money or in demo", async () => {
    const sent: unknown[] = []
    server.use(
      http.post('/api/games/:slug/launch', async ({ request, params }) => {
        const body = (await request.json()) as { mode: string }
        sent.push({ slug: params.slug, ...body })
        return HttpResponse.json({ url: `/api/dev/games/fake-${String(params.slug)}?mode=${body.mode}`, ...(body.mode === 'demo' && { demoBalanceMillimes: 100_000 }) })
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/games/bulldog-bonanza')
    const frame = await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })
    expect(frame.tagName).toBe('IFRAME')
    await vi.waitFor(() => expect(frame).toHaveAttribute('src', '/api/dev/games/fake-bulldog-bonanza?mode=real'))
    await user.click(screen.getAllByRole('radio', { name: 'Demo' })[0]!)
    await vi.waitFor(() => expect(screen.getByTitle('Bulldog Bonanza')).toHaveAttribute('src', '/api/dev/games/fake-bulldog-bonanza?mode=demo'))
    expect(sent).toEqual([
      { slug: 'bulldog-bonanza', mode: 'real', language: 'en' },
      { slug: 'bulldog-bonanza', mode: 'demo', language: 'en' },
    ])
  })

  it.each([
    ['ON_BREAK', 403, "You're taking a break. This is available again when it ends."],
    ['SELF_EXCLUDED', 403, "You've excluded yourself. This is available again when it ends."],
    ['PROVIDER_UNAVAILABLE', 503, "This service isn't available right now. Try again later."],
    ['UNAUTHENTICATED', 401, 'Log in to play, for real money or in demo.'],
    ['MONTHLY_MAX_REACHED', 409, "You've reached this month's maximum winnings. Real-money play opens again on the 1st."],
  ])('says why a %s game did not open', async (code, status, message) => {
    server.use(http.post('/api/games/:slug/launch', () => problem(status, code)))
    renderOffice('PL-1002', '/games/bulldog-bonanza')
    expect(await screen.findByText(message, {}, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.queryByTitle('Bulldog Bonanza')).toBeNull()
  })

  it('shows what a round left unpaid over the monthly maximum in game history (piece C)', async () => {
    const body = examples['GET /me/game-rounds'].body
    const capped = { ...body, items: [{ ...body.items[1]!, at: new Date().toISOString(), winMillimes: 1_000_000, unpaidMillimes: 4_000_000 }] }
    server.use(http.get('/api/me/game-rounds', () => HttpResponse.json(capped as never)))
    renderOffice('PL-1002', '/account/game-history')
    expect(await screen.findAllByText('Over monthly maximum: 4,000.000 TND', {}, { timeout: 5000 })).not.toHaveLength(0)
  })

  it('asks a visitor to log in, for real money and for the demo, without asking the API', async () => {
    const modes: string[] = []
    server.use(
      http.post('/api/games/:slug/launch', async ({ request }) => {
        modes.push(((await request.json()) as { mode: string }).mode)
        return HttpResponse.json({ url: '/api/dev/games/fake-bulldog-bonanza?mode=demo', demoBalanceMillimes: 100_000 })
      }),
    )
    const user = userEvent.setup()
    renderOffice('', '/games/bulldog-bonanza')
    expect(await screen.findByText('Log in to play, for real money or in demo.', {}, { timeout: 5000 })).toBeInTheDocument()
    await user.click(screen.getAllByRole('radio', { name: 'Demo' })[0]!)
    expect(screen.getByText('Log in to play, for real money or in demo.')).toBeInTheDocument()
    expect(screen.queryByTitle('Bulldog Bonanza')).toBeNull()
    expect(modes).toEqual([])
  })

  // Demo plays on play money (piece 2): the launch answers today's, then GET /api/me/demo-balance keeps it fresh.
  const demoLaunch = () =>
    http.post('/api/games/:slug/launch', async ({ request }) => {
      const { mode } = (await request.json()) as { mode: string }
      return HttpResponse.json(
        mode === 'demo'
          ? { url: '/api/dev/games/fake-bulldog-bonanza?mode=real&token=t-demo', demoBalanceMillimes: 100_000 }
          : { url: '/api/dev/games/fake-bulldog-bonanza?mode=real&token=t-real' },
      )
    })

  it('shows the play money, not the real balance, in demo', async () => {
    server.use(demoLaunch(), http.get('/api/me/demo-balance', () => HttpResponse.json({ balanceMillimes: 98_500 })))
    const user = userEvent.setup()
    renderOffice('PL-1002', '/games/bulldog-bonanza')
    await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })
    expect(await screen.findAllByText(/1,250\.000/)).not.toHaveLength(0)
    await user.click(screen.getAllByRole('radio', { name: 'Demo' })[0]!)
    await waitFor(() => expect(screen.getByTitle('Bulldog Bonanza')).toHaveAttribute('src', '/api/dev/games/fake-bulldog-bonanza?mode=real&token=t-demo'))
    // The badge stays above the game's window (full screen too): the provider runs demo as real play.
    expect(await screen.findByText('Demo · 98.500 TND')).toHaveClass('z-10', 'pointer-events-none')
    // The game's phone header and the site's top bars (the phone one is hidden on a game page) all say so.
    expect(screen.getAllByText('Demo balance')).toHaveLength(3)
    expect(screen.queryByText(/1,250\.000/)).toBeNull()
  })

  it('opens straight in demo from a demo link', async () => {
    const modes: string[] = []
    server.use(
      http.post('/api/games/:slug/launch', async ({ request }) => {
        const { mode } = (await request.json()) as { mode: string }
        modes.push(mode)
        return HttpResponse.json({ url: '/api/dev/games/fake-bulldog-bonanza?mode=real&token=t-demo', demoBalanceMillimes: 100_000 })
      }),
    )
    renderOffice('PL-1002', '/games/bulldog-bonanza?mode=demo')
    await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })
    expect(modes).toEqual(['demo'])
    expect(screen.getAllByRole('radio', { name: 'Demo' })[0]).toBeChecked()
  })

  it('opens and shows play money won above the daily 100 TND', async () => {
    server.use(
      http.post('/api/games/:slug/launch', () => HttpResponse.json({ url: '/api/dev/games/fake-bulldog-bonanza?mode=real&token=t-demo', demoBalanceMillimes: 101_000 })),
      http.get('/api/me/demo-balance', () => HttpResponse.json({ balanceMillimes: 250_000 })),
    )
    renderOffice('PL-1002', '/games/bulldog-bonanza?mode=demo')
    await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })
    expect(await screen.findByText('Demo · 250.000 TND')).toBeInTheDocument()
  })

  it('refreshes the play money while the game is open', async () => {
    let balance = 100_000
    server.use(demoLaunch(), http.get('/api/me/demo-balance', () => HttpResponse.json({ balanceMillimes: balance })))
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'setTimeout', 'clearTimeout'], shouldAdvanceTime: true })
    try {
      renderOffice('PL-1002', '/games/bulldog-bonanza?mode=demo')
      expect(await screen.findByText('Demo · 100.000 TND', {}, { timeout: 5000 })).toBeInTheDocument()
      balance = 95_000
      await act(() => vi.advanceTimersByTimeAsync(5_000))
      expect(await screen.findByText('Demo · 95.000 TND')).toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  }, 15_000)

  it('real money shows the real balance and never asks for play money', async () => {
    let asked = 0
    server.use(
      demoLaunch(),
      http.get('/api/me/demo-balance', () => {
        asked++
        return HttpResponse.json({ balanceMillimes: 100_000 })
      }),
    )
    renderOffice('PL-1002', '/games/bulldog-bonanza')
    await screen.findByTitle('Bulldog Bonanza', {}, { timeout: 5000 })
    expect(await screen.findAllByText(/1,250\.000/)).not.toHaveLength(0)
    expect(screen.queryByText('Demo balance')).toBeNull()
    expect(screen.getByTitle('Bulldog Bonanza').parentElement!.firstElementChild).not.toHaveClass('z-10')
    expect(asked).toBe(0)
  })

  it("shows the not-found page for a game the API doesn't have", async () => {
    server.use(http.get('/api/games/:slug', () => problem(404, 'NOT_FOUND')))
    renderOffice('', '/games/no-such-game')
    expect(await screen.findByRole('heading', { level: 1, name: /not found|can't find/i }, { timeout: 5000 })).toBeInTheDocument()
  })

  it("lists the player's rounds from the API, and the slots chip asks for slots and jackpots", async () => {
    const asked: string[][] = []
    server.use(
      http.get('/api/me/game-rounds', ({ request }) => {
        asked.push(new URL(request.url).searchParams.getAll('type'))
        return HttpResponse.json(examples['GET /me/game-rounds'].body as never)
      }),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/account/game-history')
    expect((await screen.findAllByText(/^Crash · cashed out at .?1.85×.?$/, {}, { timeout: 5000 })).length).toBeGreaterThan(0)
    expect(screen.getAllByText('Blackjack VIP').length).toBeGreaterThan(0)
    await user.click(screen.getByRole('radio', { name: /^Slots/ }))
    await vi.waitFor(() => expect(asked.at(-1)).toEqual(['slots', 'jackpot']))
  })

  it('moves game history to the new Tunis day when the page stays open past midnight', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
    vi.setSystemTime(new Date('2026-11-23T22:59:00Z')) // 23:59 in Tunis
    try {
      const days: string[] = []
      server.use(
        http.get('/api/me/game-rounds', ({ request }) => {
          days.push(new URL(request.url).searchParams.get('to') ?? '')
          return HttpResponse.json(examples['GET /me/game-rounds'].body as never)
        }),
      )
      renderOffice('PL-1002', '/account/game-history')
      await vi.waitFor(() => expect(days).toContain('2026-11-23'), { timeout: 5000 })
      vi.advanceTimersByTime(2 * 60_000)
      await vi.waitFor(() => expect(days).toContain('2026-11-24'), { timeout: 5000 })
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('owner RTP page on the API', () => {
  it("offers each game's certified variants and saves only the choices", async () => {
    let saved: Record<string, unknown> | undefined
    server.use(
      http.put('/api/office/rtp', async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>
        return HttpResponse.json(examples['PUT /office/rtp'].body as never)
      }),
    )
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/rtp')
    const choice = await screen.findByRole('combobox', { name: 'Crash Kennel RTP' }, { timeout: 5000 })
    expect(within(choice).getAllByRole('option').map((o) => o.textContent)).toEqual(['92.00%', '94.00%', '96.00%'])
    // A game the aggregator can't change is read-only.
    expect(screen.getByRole('combobox', { name: 'Blackjack VIP RTP' })).toBeDisabled()
    await user.selectOptions(choice, '9400')
    await user.click(screen.getByLabelText('Digit 1'))
    await user.paste('123456') // 2-step approval is on in the contract's RTP
    await user.click(screen.getByRole('button', { name: 'Apply changes (1)' }))
    await vi.waitFor(() => expect(saved).toBeDefined())
    expect(saved).toEqual({ floorBP: 9200, ceilingBP: 9800, targetBP: 9600, cooldownMinutes: 10, overrides: { 'bulldog-bonanza': 9400, 'crash-kennel': 9400 }, twoStep: true, totpCode: '123456' })
  })

  it('shows the games as the save answered: a choice the aggregator refused turns the game read-only', async () => {
    const body = examples['PUT /office/rtp'].body
    const refused = { ...body, games: body.games.map((g) => (g.slug === 'crash-kennel' ? { ...g, editable: false } : g)) }
    server.use(http.put('/api/office/rtp', () => HttpResponse.json(refused as never)))
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/rtp')
    const choice = await screen.findByRole('combobox', { name: 'Crash Kennel RTP' }, { timeout: 5000 })
    await user.selectOptions(choice, '9200')
    await user.click(screen.getByLabelText('Digit 1'))
    await user.paste('123456') // 2-step approval is on in the contract's RTP
    await user.click(screen.getByRole('button', { name: 'Apply changes (1)' }))
    await vi.waitFor(() => expect(screen.getByRole('combobox', { name: 'Crash Kennel RTP' })).toBeDisabled())
    // Still the variant in force at the aggregator, not the refused choice.
    expect(screen.getByRole('combobox', { name: 'Crash Kennel RTP' })).toHaveValue('9600')
  })

  it('resets every game to follow the network target: the save keeps no per-game choice', async () => {
    let saved: Record<string, unknown> | undefined
    server.use(
      http.put('/api/office/rtp', async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>
        return HttpResponse.json(examples['PUT /office/rtp'].body as never)
      }),
    )
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/rtp')
    await screen.findByRole('combobox', { name: 'Bulldog Bonanza RTP' }, { timeout: 5000 })
    await user.click(screen.getByRole('button', { name: 'Reset all to network' }))
    await user.click(screen.getByLabelText('Digit 1'))
    await user.paste('123456') // 2-step approval is on in the contract's RTP
    await user.click(screen.getByRole('button', { name: 'Apply changes (1)' }))
    await vi.waitFor(() => expect(saved).toBeDefined())
    expect(saved?.overrides).toEqual({})
  })

  // Piece 4: each player's real return with the owner's flags, on the RTP page.
  it("lists players' returns with the flagged ones marked, by period, and opens a player's games", async () => {
    const periods: string[] = []
    server.use(
      http.get('/api/office/rtp/players', ({ request }) => {
        periods.push(new URL(request.url).searchParams.get('days') ?? '')
        return HttpResponse.json(examples['GET /office/rtp/players'].body)
      }),
    )
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/rtp')
    const section = await screen.findByRole('region', { name: "Players' returns" }, { timeout: 5000 })
    const amira = (await within(section).findByText('Amira Ben Salah')).closest('tr')!
    expect(within(amira).getByText('Flagged')).toBeInTheDocument()
    expect(within(amira).getByText('205.41%')).toBeInTheDocument()
    expect(within((await within(section).findByText('Yassine Mansouri')).closest('tr')!).queryByText('Flagged')).toBeNull()
    await user.click(within(section).getByRole('radio', { name: '30 days' }))
    await vi.waitFor(() => expect(periods.at(-1)).toBe('30'))
    await user.click(within(section).getByRole('button', { name: 'Games of Amira Ben Salah' }))
    expect(await within(section).findByText('Bulldog Bonanza')).toBeInTheDocument()
    expect(within(section).getByText('237.77%')).toBeInTheDocument()
  })

  it('saves the flags in basis points, and refuses a lower flag that is not below the upper one', async () => {
    let sent: unknown
    server.use(
      http.put('/api/office/rtp/player-flags', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json(examples['PUT /office/rtp/player-flags'].body)
      }),
    )
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/rtp')
    const section = await screen.findByRole('region', { name: "Players' returns" }, { timeout: 5000 })
    const below = await within(section).findByLabelText('Flag below (%)')
    await vi.waitFor(() => expect(below).toHaveValue('80'))
    const above = within(section).getByLabelText('Flag above (%)')
    await user.clear(above)
    await user.type(above, '50')
    await user.click(within(section).getByRole('button', { name: 'Save flags' }))
    expect(within(section).getByText('The lower flag must be below the upper one.')).toBeInTheDocument()
    expect(sent).toBeUndefined()
    await user.clear(above)
    await user.type(above, '200')
    await user.click(within(section).getByRole('button', { name: 'Save flags' }))
    expect(await within(section).findByText('Flags saved')).toBeInTheDocument()
    expect(sent).toEqual({ playerMinBP: 8000, playerMaxBP: 20000 })
  })
})
