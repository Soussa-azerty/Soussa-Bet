import { delay, http, HttpResponse } from 'msw'
import { examples } from './examples.gen'

// The office API answers with the contract's own examples (backend/api/openapi.yaml → examples.gen.ts), so the
// mocks can't drift from what the Go handlers are tested to return. shortcut: every role gets the same example.
const DEMO_CODE = '123456'
// The waiting cash-out code in the examples (CC-21004, Yassine's 200 TND).
const WAITING_CODE = '482917'
const totpInvalid = () =>
  HttpResponse.json({ code: 'FORBIDDEN', message: "That authenticator code isn't right.", details: { reason: 'TOTP_INVALID' } }, { status: 403 })
const problem = (status: number, code: string, details?: unknown) => HttpResponse.json({ code, message: code, details }, { status })

type Method = 'get' | 'post' | 'put' | 'delete'
const answer = (key: keyof typeof examples) => {
  const { status, body } = examples[key]
  return HttpResponse.json(body as never, { status })
}

const csv = '﻿"When (Tunis)","Type","Ref","Event","By","From","To","Amount (TND)","Note","Status"\r\n"2026-10-17 10:12:00","TX","TX-90413","transfer","OWNER · Owner","OWNER · Owner","SA-01 · Tunis North","250000.000","Weekend float",""'

// Counter cash-outs confirmed by SMS: each challenge texts a code to the fake inbox (GET /api/dev/sms, like the
// dev server's fake provider), 3 tries.
export const inbox: Array<{ to: string; text: string; at: string }> = []

export const officeHandlers = [
  // The authenticator code is checked again for these, like the real API.
  ...(['/api/office/reserve/additions', '/api/office/me/password'] as const).map((path) =>
    http.post(path, async ({ request }) => {
      await delay()
      const { totpCode } = (await request.json()) as { totpCode?: string }
      return totpCode === DEMO_CODE ? answer(path === '/api/office/me/password' ? 'POST /office/me/password' : 'POST /office/reserve/additions') : totpInvalid()
    }),
  ),
  http.get('/api/office/ledger.csv', () => new HttpResponse(csv, { headers: { 'Content-Type': 'text/csv; charset=utf-8' } })),
  http.post('/api/office/counter/cash-outs', async () => {
    await delay()
    return answer('POST /office/counter/cash-outs')
  }),
  http.get('/api/dev/sms', () => HttpResponse.json(inbox)),
  ...(['/api/office/counter/codes/check', '/api/office/counter/codes/:ref/pay'] as const).map((path) =>
    http.post(path, async ({ request }) => {
      await delay()
      const { code } = (await request.json()) as { code: string }
      if (code.replace(/\D/g, '') !== WAITING_CODE) return problem(400, 'CODE_INVALID', { attemptsLeft: 4 })
      return answer(path.endsWith('pay') ? 'POST /office/counter/codes/{ref}/pay' : 'POST /office/counter/codes/check')
    }),
  ),
  ...(Object.keys(examples) as Array<keyof typeof examples>)
    .filter((key) => key.includes(' /office/') || key.includes(' /cash-out-codes'))
    .map((key) => {
      const [method, path] = key.split(' ') as [string, string]
      return http[method.toLowerCase() as Method](`/api${path.replace(/\{(\w+)\}/g, ':$1')}`, async () => {
        await delay()
        return answer(key)
      })
    }),
]
