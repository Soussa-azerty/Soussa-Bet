import { delay, http, HttpResponse } from 'msw'
import { accounts, thisDevice, toSession } from './db'
import { officeHandlers } from './office'
import { playerHandlers } from './player'

// The fake server remembers who is signed in on this browser, so a reload keeps the session like the real cookie would.
const SESSION_KEY = 'mock-api:session'
// A staff password was right; the authenticator code is still to come.
const PENDING_KEY = 'mock-api:pending'
const DEMO_CODE = '123456'

const fail = (status: number, code: string, message: string, details?: unknown) => HttpResponse.json({ code, message, details }, { status })

export const handlers = [
  http.get('/api/session', () => {
    const account = accounts.find((a) => a.accountId === localStorage.getItem(SESSION_KEY))
    return account ? HttpResponse.json(toSession(account)) : fail(401, 'UNAUTHENTICATED', 'Log in to continue.')
  }),

  http.post('/api/auth/login', async ({ request }) => {
    await delay()
    const { mobile, password } = (await request.json()) as { mobile?: string; password?: string }
    const account = accounts.find((a) => a.mobile === mobile)

    if (!account || account.password !== password) {
      return fail(401, 'INVALID_CREDENTIALS', "That mobile number and password don't match.")
    }
    if (account.signedInElsewhere) {
      return fail(409, 'DEVICE_IN_USE', "You're already signed in on another device.", {
        activeDevice: account.signedInElsewhere,
        thisDevice: { ...thisDevice, refusedAt: new Date().toISOString() },
      })
    }
    if (account.role !== 'player') {
      // Staff continue with their authenticator code, like the real API (backend Task 4.9).
      localStorage.setItem(PENDING_KEY, account.accountId)
      return fail(401, 'TOTP_REQUIRED', 'Enter the code from your authenticator app.', { enrolled: true })
    }
    localStorage.setItem(SESSION_KEY, account.accountId)
    return HttpResponse.json(toSession(account))
  }),

  // The demo authenticator code for every staff account (frontend/README.md).
  http.post('/api/auth/totp', async ({ request }) => {
    await delay()
    const { code } = (await request.json()) as { code?: string }
    const account = accounts.find((a) => a.accountId === localStorage.getItem(PENDING_KEY))
    if (!account) return fail(401, 'UNAUTHENTICATED', 'Log in to continue.', { reason: 'NO_SESSION' })
    if (code !== DEMO_CODE) return fail(400, 'CODE_INVALID', "That code isn't right.")
    localStorage.removeItem(PENDING_KEY)
    localStorage.setItem(SESSION_KEY, account.accountId)
    return HttpResponse.json(toSession(account))
  }),

  http.post('/api/auth/logout', () => {
    localStorage.removeItem(SESSION_KEY)
    return new HttpResponse(null, { status: 204 })
  }),

  http.post('/api/auth/password-reset-requests', async ({ request }) => {
    await delay()
    const { mobile = '' } = (await request.json()) as { mobile?: string }
    // Same answer whether or not the account exists, so the form can't be used to find out who has one.
    return HttpResponse.json(
      { reference: 'PW-0418', createdAt: new Date().toISOString(), maskedMobile: `+216 •• ••• ${mobile.slice(-3)}` },
      { status: 202 },
    )
  }),

  ...officeHandlers,
  ...playerHandlers,
]
