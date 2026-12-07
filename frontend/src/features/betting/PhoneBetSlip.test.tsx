import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { routes } from '@/app/router'

// jsdom has no layout, no <dialog> methods and no real pointers: give the sheet a height and a close() to watch.
async function sheetOnSports() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={createMemoryRouter(routes, { initialEntries: ['/sports'] })} />
    </QueryClientProvider>,
  )
  await screen.findAllByRole('heading', { level: 1 }, { timeout: 5000 }) // the lazy page's first load, under a full parallel run
  // Role queries over a closed dialog (hidden: true) walk the whole page and time out; select it directly.
  const sheet = document.querySelector<HTMLDialogElement>('dialog[aria-label="Bet slip"]')!
  const close = vi.fn()
  Object.assign(sheet, { close })
  Object.defineProperty(sheet, 'offsetHeight', { value: 600 })
  const content = sheet.firstElementChild as HTMLElement
  content.setPointerCapture = () => {}
  const grabber = content.firstElementChild as HTMLElement
  return { sheet, close, content, grabber }
}

const rest = () => new Promise((resolve) => setTimeout(resolve, 150)) // the finger rests before letting go: no flick

describe('phone bet slip sheet', () => {
  it('follows the finger and springs back to full height after a short slow drag', async () => {
    const { sheet, close, grabber } = await sheetOnSports()
    fireEvent.pointerDown(grabber, { clientY: 0 })
    fireEvent.pointerMove(grabber, { clientY: 60 })
    expect(sheet.style.translate).toMatch(/60px/)
    await rest()
    fireEvent.pointerUp(grabber, { clientY: 60 })
    expect(close).not.toHaveBeenCalled()
    expect(sheet.style.translate).toBe('')
  })

  it('stops halfway down the screen when dragged from anywhere on it, then closes on a flick from there', async () => {
    const { sheet, close, content } = await sheetOnSports()
    const slip = content.querySelector('h2')!
    fireEvent.pointerDown(slip, { clientY: 100 })
    fireEvent.pointerMove(slip, { clientY: 350 })
    await rest()
    fireEvent.pointerUp(slip, { clientY: 350 })
    expect(sheet.style.translate).toBe(`0 ${600 - window.innerHeight / 2}px`)

    fireEvent.pointerDown(slip, { clientY: 400 })
    fireEvent.pointerMove(slip, { clientY: 420 })
    fireEvent.pointerUp(slip, { clientY: 420 })
    expect(close).toHaveBeenCalledOnce()
  })

  it('closes on a quick flick down, even a short one', async () => {
    const { close, grabber } = await sheetOnSports()
    fireEvent.pointerDown(grabber, { clientY: 0 })
    fireEvent.pointerMove(grabber, { clientY: 30 })
    fireEvent.pointerMove(grabber, { clientY: 60 })
    fireEvent.pointerUp(grabber, { clientY: 60 })
    expect(close).toHaveBeenCalledOnce()
  })

  it('leaves a tap alone', async () => {
    const { sheet, close, grabber } = await sheetOnSports()
    fireEvent.pointerDown(grabber, { clientY: 0 })
    fireEvent.pointerMove(grabber, { clientY: 4 })
    fireEvent.pointerUp(grabber, { clientY: 4 })
    expect(sheet.style.translate).toBe('')
    expect(close).not.toHaveBeenCalled()
  })
})
