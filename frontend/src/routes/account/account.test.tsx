import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it } from 'vitest'
import { examples } from '@/mocks/examples.gen'
import { renderOffice } from '@/test/renderOffice'
import { server } from '@/test/server'

// Plan Task 7.8: sign-up and the account pages on the API (the fake API answers with the contract's examples).

type Listener = Parameters<typeof server.events.on<'request:start'>>[1]
const listeners: Listener[] = []
afterEach(() => listeners.splice(0).forEach((l) => server.events.removeListener('request:start', l)))

/** Records every request to the fake API whose path matches, with its search and JSON body. */
function record(match: RegExp) {
  const seen: Array<{ method: string; path: string; search: string; body: unknown }> = []
  const listener: Listener = async ({ request }) => {
    const url = new URL(request.url)
    if (!match.test(url.pathname)) return
    const body = request.method === 'GET' || request.method === 'DELETE' ? undefined : await request.clone().json().catch(() => undefined)
    seen.push({ method: request.method, path: url.pathname, search: url.search, body })
  }
  listeners.push(listener)
  server.events.on('request:start', listener)
  return seen
}

const lookup = { timeout: 5000 }
// The sign-up flows take many steps across lazily loaded pages: slow under a full parallel run.
const long = 30_000

/** Sign-up steps 1 and 2 for Amira: the code texted to her mobile proves it, then her details and counter 0142. */
async function signUpToStep3(user: ReturnType<typeof userEvent.setup>) {
  renderOffice('', '/signup')
  await user.type(await screen.findByLabelText('Mobile number', undefined, lookup), '20 123 456')
  await user.type(screen.getByLabelText('Email'), 'amira@example.com')
  await user.type(screen.getByLabelText('Password'), 'Bulldog-7392')
  await user.click(screen.getByRole('button', { name: 'Continue' }))
  expect(await screen.findByText('Enter the code we texted', undefined, lookup)).toBeInTheDocument()
  const [sms] = (await (await fetch('/api/dev/sms')).json()) as Array<{ to: string; text: string }>
  expect(sms!.to).toBe('+21620123456')
  await user.type(screen.getByLabelText('Code'), /\b(\d{6})\b/.exec(sms!.text)![1]!)
  await user.click(screen.getByRole('button', { name: 'Confirm my number' }))
  await user.type(await screen.findByLabelText('First name', undefined, lookup), 'Amira')
  await user.type(screen.getByLabelText('Last name'), 'Ben Salah')
  await user.type(screen.getByLabelText('Day'), '12')
  await user.type(screen.getByLabelText('Month'), '03')
  await user.type(screen.getByLabelText('Year'), '1998')
  await user.selectOptions(screen.getByLabelText('Governorate'), 'Ariana')
  await user.type(screen.getByLabelText('Address'), '12 rue de Marseille')
  await user.click(await screen.findByRole('radio', { name: /0142 · Ariana Soghra/ }, lookup))
  await user.click(screen.getByRole('button', { name: 'Continue' }))
  await user.click(await screen.findByRole('checkbox', { name: /I'm 18 or older/ }, lookup))
}

describe('sign-up on the API', () => {
  it('proves the mobile with the texted code, picks a counter, then creates the account and lands on Verification', async () => {
    const seen = record(/^\/api\/(signup|counters)/)
    const user = userEvent.setup()
    await signUpToStep3(user)
    // Step 1 sent the Turnstile token with the mobile; step 2 listed the chosen governorate's counters.
    expect(seen.find((r) => r.path === '/api/signup/mobile-challenges')?.body).toEqual({ mobile: '20123456', turnstileToken: '' })
    expect(seen.some((r) => r.path === '/api/counters' && r.search === '?governorate=Ariana')).toBe(true)

    // Step 3: no welcome offer to pick; the account, then this browser is signed in and lands on Verification.
    expect(screen.queryByRole('radio')).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(await screen.findByText('Steps done: 2 of 3', undefined, lookup)).toBeInTheDocument()
    expect(seen.find((r) => r.path === '/api/signup')?.body).toEqual({
      verificationToken: 'k1.c2lnbnVwLXRva2VuLWV4YW1wbGU',
      email: 'amira@example.com',
      password: 'Bulldog-7392',
      firstName: 'Amira',
      lastName: 'Ben Salah',
      dob: '1998-03-12',
      governorate: 'Ariana',
      address: '12 rue de Marseille',
      counterId: '0142',
      offer: 'none',
      marketing: false,
      termsAccepted: true,
    })
  }, long)

  it('says only after the code that a mobile already has an account', async () => {
    server.use(
      http.post('/api/signup/mobile-challenges/:id/verify', () =>
        HttpResponse.json({ code: 'CONFLICT', message: 'taken', details: { reason: 'MOBILE_TAKEN' } }, { status: 409 }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('', '/signup')
    await user.type(await screen.findByLabelText('Mobile number', undefined, lookup), '50 482 917')
    await user.type(screen.getByLabelText('Email'), 'y@example.com')
    await user.type(screen.getByLabelText('Password'), 'Bulldog-7392')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await user.type(await screen.findByLabelText('Code', undefined, lookup), '123456')
    await user.click(screen.getByRole('button', { name: 'Confirm my number' }))
    expect(await screen.findByText('This mobile number already has an account. Log in instead.', undefined, lookup)).toBeInTheDocument()
  }, long)

  it("says when the mobile's proof has run out (30 minutes) instead of a generic error", async () => {
    server.use(
      http.post('/api/signup', () =>
        HttpResponse.json(
          { code: 'VALIDATION', message: 'Check the highlighted fields.', details: { fields: { verificationToken: 'common.validation.mobileUnverified' } } },
          { status: 400 },
        ),
      ),
    )
    const user = userEvent.setup()
    await signUpToStep3(user)
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(await screen.findByText('Your mobile number needs confirming again. Go back to step 1 for a new code.', undefined, lookup)).toBeInTheDocument()
  }, long)
})

describe('account pages on the API', () => {
  it('uploads the proof of address to the presigned URL, then submits it', async () => {
    const seen = record(/^\/(api\/me\/verification|uploads)/)
    const user = userEvent.setup()
    renderOffice('PL-1002', '/account/verification')
    const input = await screen.findByLabelText('Proof of address', undefined, lookup)
    const file = new File(['\x89PNG'], 'bill.png', { type: 'image/png' })
    await user.upload(input, file)
    expect(await screen.findByText('Checking your file…', undefined, lookup)).toBeInTheDocument()
    expect(seen.map((r) => `${r.method} ${r.path}`)).toEqual([
      'GET /api/me/verification',
      'POST /api/me/verification/proof-of-address/upload-url',
      'PUT /uploads/verif/P-104233/0b7e2f4e-7a43-4b8e-9a3c-1c2d3e4f5a6b.png',
      'POST /api/me/verification/proof-of-address',
    ])
    expect(seen[1]!.body).toEqual({ contentType: 'image/png', sizeBytes: file.size })
    expect(seen[3]!.body).toEqual({ objectKey: 'verif/P-104233/0b7e2f4e-7a43-4b8e-9a3c-1c2d3e4f5a6b.png' })
  })

  it('saves only the editable fields that changed on Personal details', async () => {
    const seen = record(/^\/api\/me$/)
    const user = userEvent.setup()
    renderOffice('PL-1002', '/account/personal')
    const email = await screen.findByLabelText('Email', undefined, lookup)
    expect(screen.getAllByText('Yassine Mansouri').length).toBeGreaterThan(0) // locked: shown, not edited
    await user.clear(email)
    await user.type(email, 'new@example.com')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByText('Changes saved', undefined, lookup)).toBeInTheDocument()
    expect(seen.find((r) => r.method === 'PATCH')?.body).toEqual({ email: 'new@example.com' })
  })

  it('starts a break on the API and shows until when', async () => {
    const seen = record(/^\/api\/me\/safer-gambling/)
    server.use(
      http.post('/api/me/safer-gambling/break', () =>
        HttpResponse.json({ ...(examples['GET /me/safer-gambling'].body as object), breakUntil: '2026-10-18T18:30:00Z' }),
      ),
    )
    const user = userEvent.setup()
    renderOffice('PL-1002', '/account/safer-gambling')
    await user.click(await screen.findByRole('button', { name: 'Start 24-hour break' }, lookup))
    await user.click(await screen.findByRole('button', { name: 'Start break' }, lookup))
    expect(await screen.findByText('Your break has started', undefined, lookup)).toBeInTheDocument()
    expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ length: '24h' })
  })

  it('asks the API for each transfer filter', async () => {
    const seen = record(/^\/api\/wallet\/movements$/)
    const user = userEvent.setup()
    renderOffice('PL-1002', '/account/transfers')
    await user.click(await screen.findByRole('radio', { name: /^Withdrawals/ }, lookup))
    await waitFor(() => expect(seen.some((r) => new URLSearchParams(r.search).get('type') === 'withdrawals')).toBe(true))
    expect(seen.every((r) => new URLSearchParams(r.search).get('from') !== null)).toBe(true)
  })

  it('shows money sent from above as Received', async () => {
    const at = new Date().toISOString()
    server.use(
      http.get('/api/wallet/movements', () =>
        HttpResponse.json({ rows: [{ at, kind: 'received', ref: 'TX-90414', status: 'completed', amountMillimes: 25_000 }] }),
      ),
    )
    renderOffice('PL-1002', '/account/transfers')
    expect((await screen.findAllByText('Received', undefined, lookup)).length).toBeGreaterThan(0)
    expect(screen.getAllByText('TX-90414').length).toBeGreaterThan(0)
  })

  it('shows a skipped cashback day from the API as Not paid, withdrawal within 24h, 0.000', async () => {
    const at = new Date().toISOString()
    server.use(
      http.get('/api/wallet/movements', () =>
        HttpResponse.json({ rows: [{ at, kind: 'cashback', ref: 'CB-90211', status: 'notPaid', amountMillimes: 0 }] }),
      ),
    )
    renderOffice('PL-1002', '/account/transfers')
    const rows = await screen.findAllByText('Not paid', undefined, lookup)
    expect(rows.length).toBeGreaterThan(0)
    expect(screen.getAllByText(/Withdrawal within 24h/).length).toBeGreaterThan(0)
    expect(screen.getAllByText('CB-90211').length).toBeGreaterThan(0)
  })

  it("shows the account menu's badge from the API's verification state", async () => {
    server.use(
      http.get('/api/me/verification', () =>
        HttpResponse.json({
          steps: [
            { key: 'mobile', status: 'done' },
            { key: 'details', status: 'todo' },
            { key: 'proofOfAddress', status: 'rejected', reason: 'x' },
          ],
          complete: false,
        }),
      ),
    )
    renderOffice('PL-1002', '/account')
    // The sidebar (desktop) and the menu (phones) both carry it.
    expect(await screen.findAllByText('2 to do', undefined, lookup)).toHaveLength(2)
    expect(screen.getByText('Steps done: 1 of 3')).toBeInTheDocument()
  })
})

describe('verification never blocks withdrawals', () => {
  it('shows no deadline or blocked warning, even if an old answer still carries one', async () => {
    server.use(
      http.get('/api/me/verification', () =>
        HttpResponse.json({
          steps: [
            { key: 'mobile', status: 'done' },
            { key: 'details', status: 'todo' },
            { key: 'proofOfAddress', status: 'todo' },
          ],
          complete: false,
          deadline: '2020-01-01T00:00:00Z',
          withdrawalsBlocked: true,
        }),
      ),
    )
    renderOffice('PL-1002', '/account/verification')
    expect(await screen.findByText('Steps done: 1 of 3', undefined, lookup)).toBeInTheDocument()
    expect(screen.queryByText(/withdrawals are paused|to keep withdrawals open/)).toBeNull()
  })

  it('words a jackpot win in the recent notifications (casino extras, piece 3)', async () => {
    const body = examples['GET /me/notifications'].body
    server.use(
      http.get('/api/me/notifications', () =>
        HttpResponse.json({
          ...body,
          items: [{ id: '40', topic: 'money', template: 'jackpot_won', data: { tier: 'major', amountMillimes: 7_500_000 }, createdAt: '2026-11-29T18:20:00Z', read: false }],
        }),
      ),
    )
    renderOffice('PL-1002', '/account/notifications')
    expect(await screen.findByText('You won the Major jackpot: 7,500.000 TND.', undefined, lookup)).toBeInTheDocument()
  })
})

describe('proof-of-address review', () => {
  it('lets the reviewer approve, or reject with a reason', async () => {
    const seen = record(/^\/api\/office\/verifications\//)
    const user = userEvent.setup()
    renderOffice('OWNER', '/owner/verifications')
    const card = (await screen.findByText('Yassine Mansouri · P-104233', undefined, lookup)).closest('li')!
    const reject = within(card).getByRole('button', { name: 'Reject' })
    expect(reject).toBeDisabled() // a reason first
    await user.type(within(card).getByLabelText("Why it isn't accepted (the player sees this)"), 'Blurred')
    await user.click(reject)
    const approve = within(card).getByRole('button', { name: 'Approve' })
    await waitFor(() => expect(approve).toBeEnabled()) // disabled while the reject is on its way
    await user.click(approve)
    await waitFor(() =>
      expect(seen.map((r) => `${r.method} ${r.path}`)).toEqual(['POST /api/office/verifications/12/reject', 'POST /api/office/verifications/12/approve']),
    )
    expect(seen[0]!.body).toEqual({ reason: 'Blurred' })
  })
})
