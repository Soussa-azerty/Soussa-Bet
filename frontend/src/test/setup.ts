import '@testing-library/jest-dom/vitest'
import '@/i18n'
import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll } from 'vitest'
import { server } from './server'

beforeAll(() => {
  server.listen({ onUnhandledFrame: 'error' })
  // Node's fetch rejects relative URLs like /api/session; resolve them against the page as a browser does.
  const mockedFetch = globalThis.fetch
  globalThis.fetch = (input, init) => mockedFetch(typeof input === 'string' ? new URL(input, location.href) : input, init)
  // jsdom has no modal dialogs (the Confirm component opens one): open them as plain ones.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false
  }
})

afterEach(() => {
  cleanup()
  server.resetHandlers()
  localStorage.clear()
  sessionStorage.clear() // the sign-up draft and the signed-out reason live there
})

afterAll(() => server.close())
