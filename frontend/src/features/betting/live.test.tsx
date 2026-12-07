import { QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { routes } from '@/app/router'
import { examples } from '@/mocks/examples.gen'
import { server } from '@/test/server'

/** Stands in for the browser's EventSource (jsdom has none): each test opens, feeds and drops the page's stream. */
class FakeEventSource {
  static streams: FakeEventSource[] = []
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSED = 2
  readyState = 0
  onopen: (() => void) | null = null
  onerror: (() => void) | null = null
  private listeners = new Map<string, Array<(event: MessageEvent) => void>>()
  readonly url: string
  constructor(url: string) {
    this.url = url
    FakeEventSource.streams.push(this)
  }
  addEventListener(name: string, listener: (event: MessageEvent) => void) {
    this.listeners.set(name, [...(this.listeners.get(name) ?? []), listener])
  }
  close() {
    this.readyState = 2
  }
  open() {
    this.readyState = 1
    this.onopen?.()
  }
  send(name: string, data: unknown) {
    for (const listener of this.listeners.get(name) ?? []) listener(new MessageEvent(name, { data: JSON.stringify(data) }))
  }
  drop() {
    this.readyState = 2
    this.onerror?.()
  }
}

/** The page's stream once it follows `topic` (the stream reopens as the page's topics settle). */
const streamWith = (topic: string) =>
  waitFor(
    () => {
      const stream = FakeEventSource.streams.filter((s) => s.readyState !== 2).at(-1)
      expect(stream?.url).toContain(topic)
      return stream!
    },
    { timeout: 3000 },
  )

const placed = examples['POST /bets']
// The contract's example bets, placed just now: the page's date filter counts back from today.
const mine = { bets: examples['GET /bets'].body.bets.map((bet) => ({ ...bet, placedAt: new Date().toISOString() })) }

function renderAt(path: string, account?: string) {
  if (account) localStorage.setItem('mock-api:session', account)
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

// The desktop column and the phone sheet hold the same slip and jsdom shows both: act on the first.
const first = async (role: 'checkbox' | 'button', name: string | RegExp) => (await screen.findAllByRole(role, { name }, { timeout: 5000 }))[0]!

beforeEach(() => {
  FakeEventSource.streams = []
  vi.stubGlobal('EventSource', FakeEventSource)
})
afterEach(() => vi.unstubAllGlobals())

describe('live sports', () => {
  it('shows live prices from the stream on the odds buttons', async () => {
    renderAt('/sports', 'PL-1002')
    await first('checkbox', 'Espérance de Tunis at 1.45')
    const stream = await streamWith('event:1')
    expect(stream.url).toMatch(/wallet/)
    act(() => {
      stream.open()
      stream.send('price', { marketId: 11, outcomeId: 101, oddsCenti: 150, version: 1729184400000001 })
    })
    await first('checkbox', 'Espérance de Tunis at 1.50')
    // An older version arriving late changes nothing; a suspension closes the market's prices.
    act(() => stream.send('price', { marketId: 11, outcomeId: 101, oddsCenti: 120, version: 1 }))
    expect(screen.queryAllByRole('checkbox', { name: 'Espérance de Tunis at 1.20' })).toHaveLength(0)
    act(() => stream.send('market', { marketId: 11, status: 'suspended' }))
    await waitFor(() => expect(screen.getAllByRole('checkbox', { name: 'Espérance de Tunis at 1.50' })[0]).toBeDisabled())
  })

  it('highlights a price that moves in the slip, and the next Place bet sends the new price', async () => {
    const user = userEvent.setup()
    let sent: unknown
    server.use(
      http.post('/api/bets', async ({ request }) => {
        sent = await request.json()
        return HttpResponse.json(placed.body, { status: 201 })
      }),
    )
    renderAt('/sports', 'PL-1002')
    await user.click(await first('checkbox', 'Inter at 2.70'))
    const stream = await streamWith('event:2')
    act(() => {
      stream.open()
      stream.send('price', { marketId: 21, outcomeId: 201, oddsCenti: 280, version: 1729184400000002 })
    })
    expect(await screen.findAllByText('Odds changed')).not.toHaveLength(0)
    await user.click(await first('button', 'Place bet · 20.000 TND'))
    await waitFor(() =>
      expect(sent).toMatchObject({ mode: 'singles', stakeMillimes: 20000, selections: [{ outcomeId: 201, oddsCenti: 280, priceVersion: 1729184400000002 }] }),
    )
    expect(await screen.findAllByText('Bet placed. Good luck!')).not.toHaveLength(0)
  })

  it('says why a slip was refused, and takes the new prices a PRICE_CHANGED gives', async () => {
    const user = userEvent.setup()
    const bodies: unknown[] = []
    let answer = () =>
      HttpResponse.json(
        { code: 'PRICE_CHANGED', message: '', details: { prices: [{ outcomeId: 201, oddsCenti: 260, priceVersion: 1729184400000003 }] } },
        { status: 409 },
      )
    server.use(
      http.post('/api/bets', async ({ request }) => {
        bodies.push(await request.json())
        return answer()
      }),
    )
    renderAt('/sports', 'PL-1002')
    await user.click(await first('checkbox', 'Inter at 2.70'))
    await user.click(await first('button', 'Place bet · 20.000 TND'))
    expect(await screen.findAllByText('The odds have changed. Check the new odds and try again.')).not.toHaveLength(0)
    expect(screen.getAllByText('Odds changed')).not.toHaveLength(0)

    answer = () => HttpResponse.json({ code: 'MARKET_SUSPENDED', message: '' }, { status: 409 })
    await user.click(await first('button', 'Place bet · 20.000 TND'))
    expect(await screen.findAllByText('Betting on this market is suspended for now.')).not.toHaveLength(0)
    expect(bodies[1]).toMatchObject({ selections: [{ outcomeId: 201, oddsCenti: 260, priceVersion: 1729184400000003 }] })
  })

  it('retries a slip whose answer was lost under the same Idempotency-Key, and takes a new one once the slip changes', async () => {
    const user = userEvent.setup()
    const keys: Array<string | null> = []
    server.use(
      http.post('/api/bets', ({ request }) => {
        keys.push(request.headers.get('Idempotency-Key'))
        return HttpResponse.error() // the bet may have been placed; the answer never arrived
      }),
    )
    renderAt('/sports', 'PL-1002')
    await user.click(await first('checkbox', 'Inter at 2.70'))
    const place = () => first('button', 'Place bet · 20.000 TND')
    await user.click(await place())
    await waitFor(() => expect(keys).toHaveLength(1))
    await user.click(await place())
    await waitFor(() => expect(keys).toHaveLength(2))
    expect(keys[1]).toBe(keys[0])

    const stake = screen.getAllByRole('textbox', { name: /^Stake/ })[0]!
    await user.clear(stake)
    await user.type(stake, '25')
    await user.click(await first('button', 'Place bet · 25.000 TND'))
    await waitFor(() => expect(keys).toHaveLength(3))
    expect(keys[2]).not.toBe(keys[0])
  })

  it('shows a live bet as placing while it waits the in-play delay', async () => {
    const user = userEvent.setup()
    let release = () => {}
    server.use(
      http.post('/api/bets', async () => {
        await new Promise<void>((resolve) => (release = resolve))
        return HttpResponse.json(placed.body, { status: 201 })
      }),
    )
    renderAt('/sports', 'PL-1002')
    await user.click(await first('checkbox', 'Espérance de Tunis at 1.45'))
    await user.click(await first('button', 'Place bet · 20.000 TND'))
    expect(await first('button', 'Placing bet…')).toBeDisabled()
    expect(screen.getAllByText('Live bet: the odds are checked again in a few seconds.')).not.toHaveLength(0)
    release()
    expect(await screen.findAllByText('Bet placed. Good luck!')).not.toHaveLength(0)
  })

  it('reconnects the stream after a drop and reloads what the page shows', async () => {
    let loads = 0
    server.use(
      http.get('/api/events', () => {
        loads++
        return HttpResponse.json(examples['GET /events'].body)
      }),
    )
    renderAt('/sports')
    await first('checkbox', 'Espérance de Tunis at 1.45')
    const stream = await streamWith('event:1')
    expect(stream.url).not.toMatch(/wallet|bets/) // signed out: event topics only
    act(() => stream.open())
    const before = loads
    act(() => stream.drop()) // a refused or broken stream isn't retried by the browser: the hook does it
    const again = await waitFor(
      () => {
        const next = FakeEventSource.streams.at(-1)!
        expect(next).not.toBe(stream)
        return next
      },
      { timeout: 5000 },
    )
    expect(again.url).toBe(stream.url)
    act(() => again.open())
    await waitFor(() => expect(loads).toBeGreaterThan(before))
  })
})

describe('my bets', () => {
  it('lists open and settled bets from the API', async () => {
    const user = userEvent.setup()
    server.use(http.get('/api/bets', () => HttpResponse.json(mine)))
    renderAt('/my-bets', 'PL-1002')
    const open = await screen.findByRole('region', { name: 'Double' }, { timeout: 5000 })
    expect(within(open).getByText('Espérance de Tunis v Club Africain')).toBeInTheDocument()
    expect(within(open).getByRole('button', { name: 'Cash out 21.192 TND' })).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: /Settled/ }))
    const won = await screen.findByRole('region', { name: 'Single' })
    expect(within(won).getByText('Won')).toBeInTheDocument()
    expect(within(won).getByText('27.750 TND')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Double' })).not.toBeInTheDocument()
  })

  it('says how much can still be won this month when a slip could return more, and why a bet past it was refused (piece C)', async () => {
    const user = userEvent.setup()
    const wallet = examples['GET /wallet'].body
    server.use(
      http.get('/api/wallet', () => HttpResponse.json({ ...wallet, monthly: { ...wallet.monthly, paidMillimes: 99_990_000 } })),
      http.post('/api/bets', () => HttpResponse.json({ code: 'MAX_WINNINGS', message: '', details: { leftMillimes: 10_000 } }, { status: 409 })),
    )
    renderAt('/sports', 'PL-1002')
    await user.click(await first('checkbox', 'Inter at 2.70'))
    expect(await screen.findAllByText('You can still win 10.000 TND this month.', {}, { timeout: 5000 })).not.toHaveLength(0)
    await user.click(await first('button', 'Place bet · 20.000 TND'))
    expect(await screen.findAllByText('This could win more than you can still win this month.')).not.toHaveLength(0)
  })

  it('shows what a won bet left unpaid over the monthly maximum (piece C)', async () => {
    const user = userEvent.setup()
    const capped = { bets: mine.bets.map((b) => (b.status === 'won' ? { ...b, paidMillimes: 20_000, unpaidMillimes: 7_750 } : b)) }
    server.use(http.get('/api/bets', () => HttpResponse.json(capped)))
    renderAt('/my-bets', 'PL-1002')
    await screen.findByRole('region', { name: 'Double' }, { timeout: 5000 })
    await user.click(screen.getByRole('radio', { name: /Settled/ }))
    const won = await screen.findByRole('region', { name: 'Single' })
    expect(within(won).getByText('20.000 TND')).toBeInTheDocument()
    expect(within(won).getByText('Over monthly maximum: 7.750 TND')).toBeInTheDocument()
  })

  it('reloads the cash-out value when a leg’s price moves, and offers the new value when it moved again', async () => {
    const user = userEvent.setup()
    const [openBet, settledBet] = mine.bets
    let value = 21192
    const sent: unknown[] = []
    const keys: Array<string | null> = []
    let cashOut = () => HttpResponse.json({ code: 'PRICE_CHANGED', message: '', details: { cashOutMillimes: 20500 } }, { status: 409 })
    server.use(
      http.get('/api/bets', () => HttpResponse.json({ bets: [{ ...openBet, cashOutMillimes: value }, settledBet] })),
      http.post('/api/bets/:ref/cash-out', async ({ request }) => {
        sent.push(await request.json())
        keys.push(request.headers.get('Idempotency-Key'))
        return cashOut()
      }),
    )
    renderAt('/my-bets', 'PL-1002')
    await first('button', 'Cash out 21.192 TND')
    const stream = await streamWith('event:1')
    value = 20900
    act(() => {
      stream.open()
      stream.send('price', { marketId: 11, outcomeId: 101, oddsCenti: 150, version: 1729184400000001 })
    })
    await user.click(await first('button', 'Cash out 20.900 TND'))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cash out 20.900 TND' }))
    expect(await screen.findByText('The odds have changed. Check the new odds and try again.')).toBeInTheDocument()
    expect(sent[0]).toEqual({ expectedMillimes: 20900 })

    // The answer to the cash-out at 20.500 is lost (the list reloads, still offering 20.500): asking again at the same
    // value reuses its key.
    value = 20500
    cashOut = () => HttpResponse.error()
    const ask = async () => {
      await user.click(await first('button', 'Cash out 20.500 TND'))
      await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cash out 20.500 TND' }))
    }
    await ask()
    await waitFor(() => expect(sent[1]).toEqual({ expectedMillimes: 20500 }))
    cashOut = () => HttpResponse.json({ ref: openBet!.ref, status: 'cashed_out', paidMillimes: 20500 })
    await ask()
    await waitFor(() => expect(keys).toHaveLength(3))
    expect(keys[2]).toBe(keys[1])
    expect(keys[1]).not.toBe(keys[0]) // another value is another request
  })
})
