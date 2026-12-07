import { QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { StreamContext, type Stream, type StreamListener } from '@/shared/api/useStream'
import { JackpotWin } from './JackpotWin'

// The jackpot celebration (casino extras, piece 3): opened by the winner's live `notification` event.
function renderWin(player = true) {
  const listeners: StreamListener[] = []
  const followed: string[][] = []
  const stream: Stream = {
    follow: (topics) => {
      followed.push(topics)
      return () => {}
    },
    on: (name, listener) => {
      if (name === 'notification') listeners.push(listener)
      return () => {}
    },
  }
  render(
    <QueryClientProvider client={createQueryClient()}>
      <StreamContext.Provider value={stream}>
        <JackpotWin player={player} />
      </StreamContext.Provider>
    </QueryClientProvider>,
  )
  const send = (data: unknown) => act(() => listeners.forEach((l) => l(data)))
  return { send, followed }
}

const still = () =>
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: query.includes('reduce'), media: query, addEventListener() {}, removeEventListener() {} }))

afterEach(() => vi.unstubAllGlobals())

describe('JackpotWin', () => {
  it("follows the player's notifications and celebrates a jackpot win until Keep playing", async () => {
    still()
    const { send, followed } = renderWin()
    await act(() => new Promise((r) => setTimeout(r, 0)))
    expect(followed.flat()).toContain('notifications')
    expect(screen.queryByRole('dialog')).toBeNull()
    send({ type: 'jackpot', tier: 'major', amountMillimes: 7_500_000 })
    const dialog = await screen.findByRole('dialog', { name: 'Jackpot!' })
    expect(dialog).toHaveTextContent('Major jackpot')
    expect(dialog).toHaveTextContent('7,500.000 TND')
    expect(dialog).toHaveTextContent('Jackpot paid to your balance')
    fireEvent.click(screen.getByRole('button', { name: 'Keep playing' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('never counts below zero when a frame is stamped before the count starts', async () => {
    // A frame's time can be earlier than the effect's performance.now() (when the frame began, or another clock's origin).
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => setTimeout(() => cb(performance.now() - 1000), 0))
    vi.stubGlobal('cancelAnimationFrame', (id: number) => clearTimeout(id))
    const { send } = renderWin()
    send({ type: 'jackpot', tier: 'major', amountMillimes: 7_500_000 })
    const dialog = await screen.findByRole('dialog', { name: 'Jackpot!' })
    await act(() => new Promise((r) => setTimeout(r, 20)))
    expect(dialog.textContent).not.toContain('−')
  })

  it('says what a prize left unpaid over the monthly maximum (piece C)', async () => {
    still()
    const { send } = renderWin()
    await act(() => new Promise((r) => setTimeout(r, 0)))
    send({ type: 'jackpot', tier: 'minor', amountMillimes: 10_000, unpaidMillimes: 40_000 })
    const dialog = await screen.findByRole('dialog', { name: 'Jackpot!' })
    expect(dialog).toHaveTextContent('10.000 TND')
    expect(dialog).toHaveTextContent('Over monthly maximum: 40.000 TND')
  })

  it('always has a close button, and ignores other notifications', async () => {
    still()
    const { send } = renderWin()
    send({ type: 'cashback', amountMillimes: 1_000 })
    send({ type: 'jackpot', tier: 'grand', amountMillimes: 1_000 })
    expect(screen.queryByRole('dialog')).toBeNull()
    send({ type: 'jackpot', tier: 'minor', amountMillimes: 2_500_000 })
    await screen.findByRole('dialog', { name: 'Jackpot!' })
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it("follows nothing for someone who isn't a signed-in player", async () => {
    const { followed } = renderWin(false)
    await act(() => new Promise((r) => setTimeout(r, 0)))
    expect(followed.flat()).not.toContain('notifications')
  })
})
