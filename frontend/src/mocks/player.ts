import { delay, http, HttpResponse } from 'msw'
import { examples } from './examples.gen'
import { inbox } from './office'

// The player's account (plan Task 7.8) on the contract's examples, like the office mocks. Sign-up texts its code to
// the fake inbox (GET /api/dev/sms) and, once done, signs in as Amira (PL-1002, src/mocks/db.ts).
type Method = 'get' | 'post' | 'put' | 'patch' | 'delete'
const answer = (key: keyof typeof examples) => {
  const { status, body } = examples[key]
  return HttpResponse.json(body as never, { status })
}
const problem = (status: number, code: string, details?: unknown) => HttpResponse.json({ code, message: code, details }, { status })
const signupCodes = new Map<string, { mobile: string; code: string }>()
const statement = '﻿"When (Tunis)","Type","Ref","Status","Amount (TND)"\r\n"2026-10-17 18:02:00","cashTopUp","TP-55821","completed","160.000"'

export const playerHandlers = [
  http.post('/api/signup/mobile-challenges', async ({ request }) => {
    await delay()
    const { mobile } = (await request.json()) as { mobile: string }
    const challengeId = crypto.randomUUID()
    const code = String(100_000 + (crypto.getRandomValues(new Uint32Array(1))[0]! % 900_000))
    signupCodes.set(challengeId, { mobile: mobile.replace(/\D/g, ''), code })
    inbox.unshift({ to: `+216${mobile.replace(/\D/g, '')}`, text: `SoussaBet365: your code is ${code}. It expires in 5 min. Never share it.`, at: new Date().toISOString() })
    return HttpResponse.json({ challengeId }, { status: 201 })
  }),
  http.post('/api/signup/mobile-challenges/:id/verify', async ({ request, params }) => {
    await delay()
    const { mobile, code } = (await request.json()) as { mobile: string; code: string }
    const c = signupCodes.get(String(params.id))
    if (!c) return problem(410, 'CODE_EXPIRED')
    if (c.code !== code.replace(/\D/g, '') || c.mobile !== mobile.replace(/\D/g, '')) return problem(400, 'CODE_INVALID', { attemptsLeft: 2 })
    signupCodes.delete(String(params.id))
    return answer('POST /signup/mobile-challenges/{id}/verify')
  }),
  http.post('/api/signup', async () => {
    await delay()
    localStorage.setItem('mock-api:session', 'PL-1002')
    return answer('POST /signup')
  }),
  http.get('/api/wallet/statement.csv', () => new HttpResponse(statement, { headers: { 'Content-Type': 'text/csv; charset=utf-8' } })),
  // The fake bucket behind the presigned upload URLs.
  http.put('https://fake-r2.invalid/*', () => new HttpResponse(null, { status: 200 })),
  // The lobby example's games, filtered as the API filters them; a game page finds its game there.
  http.get('/api/games', ({ request }) => {
    const q = new URL(request.url).searchParams
    const match = (g: { kind: string; title: string; provider: string }) =>
      (!q.get('kind') || g.kind === q.get('kind')) && (!q.get('provider') || g.provider === q.get('provider')) && g.title.toLowerCase().includes((q.get('q') ?? '').toLowerCase())
    return HttpResponse.json({ items: examples['GET /games'].body.items.filter(match) })
  }),
  // Before :slug, which would read "top" as a game.
  http.get('/api/games/top', () => answer('GET /games/top')),
  http.get('/api/games/:slug', ({ params }) => {
    const game = examples['GET /games'].body.items.find((g) => g.slug === params.slug)
    return game ? HttpResponse.json(game) : problem(404, 'NOT_FOUND')
  }),
  http.put('/api/me/favourites/:slug', () => new HttpResponse(null, { status: 204 })),
  http.delete('/api/me/favourites/:slug', () => new HttpResponse(null, { status: 204 })),
  // No provider in the mock API: its "page" is the deposit's return page, where the deposit is already credited.
  http.post('/api/deposits', async () => {
    await delay()
    const { body } = examples['POST /deposits']
    return HttpResponse.json({ ...body, redirectUrl: `/wallet/deposits/${body.ref}` }, { status: 201 })
  }),
  // The sports pages ask for live and upcoming events separately: answer each with its own.
  http.get('/api/events', async ({ request }) => {
    await delay()
    const q = new URL(request.url).searchParams
    const items = examples['GET /events'].body.items.filter(
      (e) => (!q.has('live') || (e.status === 'live') === (q.get('live') === 'true')) && (!q.get('sport') || e.sport === q.get('sport')),
    )
    return HttpResponse.json({ items })
  }),
  ...(Object.keys(examples) as Array<keyof typeof examples>)
    .filter((key) => / \/(me|wallet|counters|cashback|deposits|withdrawals|games|sports|events|bets|promotions|casino)(\/|$)/.test(key))
    .map((key) => {
      const [method, path] = key.split(' ') as [string, string]
      return http[method.toLowerCase() as Method](`/api${path.replace(/\{(\w+)\}/g, ':$1')}`, async () => {
        await delay()
        return answer(key)
      })
    }),
]
