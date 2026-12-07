import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/app/queryClient'
import { routes } from '@/app/router'
import i18n from '@/i18n'
import { server } from '@/test/server'

// Demo accounts from src/mocks/db.ts.
const owner = { mobile: '50 000 001', password: 'owner-demo' }
const admin = { mobile: '50 000 003', password: 'admin-demo' }
const player = { mobile: '22 123 456', password: 'player-demo' }
const playerOnIphone = { mobile: '20 123 456', password: 'password12' }

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

async function logIn({ mobile, password }: { mobile: string; password: string }) {
  const user = userEvent.setup()
  await user.type(await screen.findByLabelText('Mobile number'), mobile)
  await user.type(screen.getByLabelText('Password'), password)
  await user.click(screen.getByRole('button', { name: 'Log in' }))
}

const signInOnThisBrowser = (accountId: string) => localStorage.setItem('mock-api:session', accountId)

// The mock API's authenticator and SMS code (src/mocks/handlers.ts, frontend/README.md).
const demoTotp = '123456'

/** Types a 6-digit code into the code boxes and submits it. */
async function enterCode(code: string, submit: string) {
  const user = userEvent.setup()
  const first = await screen.findByLabelText('Digit 1')
  for (let i = 1; i <= 6; i++) await user.clear(screen.getByLabelText(`Digit ${i}`))
  await user.type(first, code)
  await user.click(screen.getByRole('button', { name: submit }))
}

const session = { accountId: 'PL-1002', role: 'player', name: 'Amira Ben Salah', parentName: '0142 · Ariana Soghra' }

// Cloudflare accepts each token once, so every request needs its own: the fake gives each widget the next one.
describe('Turnstile, when the site has a key', () => {
  let sent: unknown[]
  beforeEach(() => {
    sent = []
    let n = 0
    vi.stubEnv('VITE_TURNSTILE_SITE_KEY', 'test-site-key')
    window.turnstile = { render: (_el, options) => (options.callback(`token-${++n}`), `widget-${n}`), remove: () => {} }
  })
  afterEach(() => {
    vi.unstubAllEnvs()
    delete window.turnstile
  })

  it('sends a new token with each log-in try', async () => {
    server.use(
      http.post('/api/auth/login', async ({ request }) => {
        sent.push(await request.json())
        return sent.length === 1 ? HttpResponse.json({ code: 'INVALID_CREDENTIALS', message: 'x' }, { status: 401 }) : HttpResponse.json(session)
      }),
    )
    renderAt('/login')
    await logIn(player)
    await screen.findByRole('alert')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))
    await waitFor(() => expect(sent).toHaveLength(2))
    expect(sent).toMatchObject([{ mobile: '+21622123456', turnstileToken: 'token-1' }, { turnstileToken: 'token-2' }])
  })

  it('sends the token with a password reset', async () => {
    server.use(
      http.post('/api/auth/password-reset-requests', async ({ request }) => {
        sent.push(await request.json())
        return HttpResponse.json({ reference: 'PW-0418', createdAt: '2026-10-17T17:05:00Z', maskedMobile: '+216 •• ••• 456' }, { status: 202 })
      }),
    )
    renderAt('/forgot-password')
    await userEvent.type(await screen.findByLabelText('Mobile number'), player.mobile)
    await userEvent.click(screen.getByRole('button', { name: i18n.t('auth.forgot.submit') }))
    await waitFor(() => expect(sent).toMatchObject([{ mobile: '+21622123456', turnstileToken: 'token-1' }]))
  })

  it('sends a new token when the sign-up code is sent again', async () => {
    server.use(
      http.post('/api/signup/mobile-challenges', async ({ request }) => {
        sent.push(await request.json())
        return sent.length === 1 ? HttpResponse.json({ challengeId: 'challenge-1' }) : HttpResponse.json({ code: 'RATE_LIMITED', message: 'x' }, { status: 429 })
      }),
    )
    renderAt('/signup')
    await userEvent.type(await screen.findByLabelText('Mobile number'), '20 123 456')
    await userEvent.type(screen.getByLabelText(i18n.t('account.personal.email')), 'name@email.com')
    await userEvent.type(screen.getByLabelText('Password'), 'my-own-Password-9')
    await userEvent.click(screen.getByRole('button', { name: i18n.t('auth.signup.continue') }))
    await userEvent.click(await screen.findByRole('button', { name: i18n.t('auth.signup.code.resend') }))
    await waitFor(() => expect(sent).toMatchObject([{ turnstileToken: 'token-1' }, { turnstileToken: 'token-2' }]))
    expect(await screen.findByRole('alert')).toBeInTheDocument() // a refused resend says so
  })
})

describe('the steps after the password', () => {
  it('signs the other device out with the SMS code when the owner allows it', async () => {
    let takeover: unknown
    server.use(
      http.post('/api/auth/login', () =>
        HttpResponse.json(
          {
            code: 'DEVICE_IN_USE',
            message: 'In use.',
            details: {
              activeDevice: { kind: 'phone', label: 'iPhone · App', ip: '102.157.•••.9', place: null, since: '2026-10-17T16:55:00Z' },
              thisDevice: { kind: 'desktop', label: 'Windows PC', ip: '41.226.•••.77', refusedAt: '2026-10-17T17:02:00Z' },
              takeoverChallengeId: 'challenge-1',
            },
          },
          { status: 409 },
        ),
      ),
      http.post('/api/auth/device-takeover', async ({ request }) => ((takeover = await request.json()), HttpResponse.json(session))),
    )
    renderAt('/login')
    await logIn(player)
    expect(await screen.findByRole('heading', { name: 'Sign the other device out?' })).toBeInTheDocument()
    await enterCode('482913', 'Log in here')
    expect(await screen.findByRole('heading', { name: 'Choose your game' })).toBeInTheDocument()
    expect(takeover).toMatchObject({ challengeId: 'challenge-1', code: '482913' })
  })

  it('asks for a new password after a reset that requires one', async () => {
    server.use(
      http.post('/api/auth/login', () => HttpResponse.json({ code: 'MUST_CHANGE_PASSWORD', message: 'Change it.' }, { status: 403 })),
      http.post('/api/auth/password', () => HttpResponse.json(session)),
    )
    renderAt('/login')
    await logIn(player)
    expect(await screen.findByRole('heading', { name: 'Choose a new password' })).toBeInTheDocument()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('New password'), 'short')
    await user.click(screen.getByRole('button', { name: 'Save and continue' }))
    expect(await screen.findByText('Use at least 8 characters')).toBeInTheDocument()
    await user.clear(screen.getByLabelText('New password'))
    await user.type(screen.getByLabelText('New password'), 'my-own-Password-9')
    await user.click(screen.getByRole('button', { name: 'Save and continue' }))
    expect(await screen.findByRole('heading', { name: 'Choose your game' })).toBeInTheDocument()
  })
})

describe('a session that ended', () => {
  afterAll(() => i18n.changeLanguage('en'))

  it.each(['en', 'fr', 'ar'])('shows the IP-changed message in %s', async (language) => {
    await i18n.changeLanguage(language)
    server.use(
      http.get('/api/session', () =>
        HttpResponse.json({ code: 'UNAUTHENTICATED', message: 'x', details: { reason: 'IP_CHANGED' } }, { status: 401 }),
      ),
    )
    const router = renderAt('/owner/overview')
    expect(await screen.findByText(i18n.t('auth.login.ended.IP_CHANGED'))).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/login')
  })
})

describe('log in', () => {
  it('checks the mobile number before calling the API', async () => {
    renderAt('/login')
    await logIn({ mobile: '123', password: 'x' })
    expect(await screen.findByText('Enter your 8-digit mobile number')).toBeInTheDocument()
    expect(screen.getByLabelText('Mobile number')).toHaveAttribute('aria-invalid', 'true')
  })

  it("gives one message when the mobile and password don't match", async () => {
    renderAt('/login')
    await logIn({ ...player, password: 'wrong' })
    expect(await screen.findByRole('alert')).toHaveTextContent("That mobile number and password don't match.")
  })

  it('refuses a second device and shows where the account is in use', async () => {
    renderAt('/login')
    await logIn(playerOnIphone)
    expect(await screen.findByText("You're already signed in on another device")).toBeInTheDocument()
    expect(screen.getByText('iPhone · App')).toBeInTheDocument()
    expect(screen.getByText('This device · Windows PC')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeEnabled()
  })

  it('sends a player to the betting site', async () => {
    const router = renderAt('/login')
    await logIn(player)
    expect(await screen.findByRole('heading', { name: 'Choose your game' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/')
    // Signed-in header: account avatar instead of "Log in" (desktop and phone bars are both in the DOM).
    expect(screen.getAllByRole('link', { name: 'Account' })).not.toHaveLength(0)
    expect(screen.queryByRole('link', { name: 'Log in' })).not.toBeInTheDocument()
  })

  it('asks staff for the authenticator code, then sends them to their own back office', async () => {
    const router = renderAt('/login')
    await logIn(owner)
    expect(await screen.findByRole('heading', { name: 'Two-step verification' })).toBeInTheDocument()
    await enterCode('000000', 'Confirm')
    expect(await screen.findByRole('alert')).toHaveTextContent("That code isn't right.")
    await enterCode(demoTotp, 'Confirm')
    expect(await screen.findByRole('heading', { name: 'Overview' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/owner/overview')
  })

  it('takes a signed-out visitor from a back-office page to log in, then back to that page', async () => {
    const router = renderAt('/admin/players')
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/login')

    await logIn(admin)
    await enterCode(demoTotp, 'Confirm')
    expect(await screen.findByRole('heading', { name: 'Players' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/admin/players')
  })
})

describe('signed in', () => {
  it("keeps staff out of other roles' areas", async () => {
    signInOnThisBrowser('AD-0142')
    const router = renderAt('/owner/ledger')
    await waitFor(() => expect(router.state.location.pathname).toBe('/admin/counter'))
  })

  it('sends staff away from the player site', async () => {
    signInOnThisBrowser('SA-01')
    const router = renderAt('/casino')
    await waitFor(() => expect(router.state.location.pathname).toBe('/super-admin/overview'))
  })

  it('logs out back to the log-in page', async () => {
    signInOnThisBrowser('OWNER')
    const router = renderAt('/owner/overview')
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Log out' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/login')
  })
})
