import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { z } from 'zod'
import { server } from '@/test/server'
import i18n from '@/i18n'
import { ApiError, apiRequest, errorKey } from './client'

const thing = z.object({ id: z.string() })

const caught = (promise: Promise<unknown>) => promise.then(() => null, (error: unknown) => error)

describe('apiRequest', () => {
  it('returns the body once it matches the schema', async () => {
    server.use(http.get('/api/thing', () => HttpResponse.json({ id: 'TX-90412' })))
    await expect(apiRequest('/thing', thing)).resolves.toEqual({ id: 'TX-90412' })
  })

  it('returns null for 204 No Content', async () => {
    server.use(http.post('/api/thing', () => new HttpResponse(null, { status: 204 })))
    await expect(apiRequest('/thing', z.null(), { method: 'POST' })).resolves.toBeNull()
  })

  it('turns an error body into an ApiError with its code, message and details', async () => {
    server.use(http.get('/api/thing', () => HttpResponse.json({ code: 'LIMIT', message: 'Over the limit.', details: { max: 500 } }, { status: 422 })))
    const error = await caught(apiRequest('/thing', thing))
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 422, code: 'LIMIT', message: 'Over the limit.', details: { max: 500 } })
  })

  it('reports UNKNOWN when an error has no readable body', async () => {
    server.use(http.get('/api/thing', () => new HttpResponse('<html>Bad gateway</html>', { status: 502 })))
    await expect(caught(apiRequest('/thing', thing))).resolves.toMatchObject({ status: 502, code: 'UNKNOWN' })
  })

  it('reports NETWORK when the request never reaches the server', async () => {
    server.use(http.get('/api/thing', () => HttpResponse.error()))
    await expect(caught(apiRequest('/thing', thing))).resolves.toMatchObject({ status: 0, code: 'NETWORK' })
  })

  it('rejects a response that breaks the contract instead of passing it on', async () => {
    server.use(http.get('/api/thing', () => HttpResponse.json({ id: 42 })))
    const error = await caught(apiRequest('/thing', thing))
    expect(error).toBeInstanceOf(z.ZodError)
  })
})

describe('idempotency', () => {
  it('sends the caller’s Idempotency-Key, unchanged on a retry', async () => {
    const keys: Array<string | null> = []
    server.use(http.post('/api/deposits', ({ request }) => (keys.push(request.headers.get('Idempotency-Key')), HttpResponse.json({ id: 'DP-1' }))))
    const key = '0b9e2a3c-6f0d-4c1e-9a55-2f3d1c7e8b10'
    await apiRequest('/deposits', thing, { method: 'POST', body: {}, idempotencyKey: key })
    await apiRequest('/deposits', thing, { method: 'POST', body: {}, idempotencyKey: key })
    await apiRequest('/deposits', thing, { method: 'POST', body: {} })
    expect(keys).toEqual([key, key, null])
  })
})

// Every error code of the backend spec §8.2 has its own message, in each language.
const specCodes = [
  'UNAUTHENTICATED', 'INVALID_CREDENTIALS', 'TOTP_REQUIRED', 'MUST_CHANGE_PASSWORD', 'DEVICE_IN_USE', 'TURNSTILE_FAILED',
  'FORBIDDEN', 'NOT_FOUND', 'VALIDATION', 'IDEMPOTENCY_KEY_REQUIRED', 'IDEMPOTENCY_MISMATCH', 'IN_PROGRESS',
  'INSUFFICIENT_FUNDS', 'LIMIT_REACHED', 'DEBT_OUTSTANDING', 'ON_BREAK', 'SELF_EXCLUDED',
  'PRICE_CHANGED', 'MARKET_SUSPENDED', 'CODE_INVALID', 'CODE_EXPIRED', 'CODE_LOCKED', 'RATE_LIMITED',
  'PROVIDER_UNAVAILABLE', 'INTERNAL', 'CONFLICT', 'MAX_WINNINGS', 'MONTHLY_MAX_REACHED',
]

// Every field-error key the backend sends in VALIDATION's details.fields (backend/internal/office, auth, reports).
const validationKeys = [
  'amount', 'mobile', 'mobileTaken', 'passwordShort', 'currentPassword', 'dob', 'underage', 'email', 'required', 'tooLong',
  'range', 'date', 'period', 'limit', 'cursor', 'role', 'status', 'events', 'bonusCode',
].map((k) => `common.validation.${k}`)

describe('errorKey', () => {
  it.each(['en', 'fr', 'ar'])('maps every API error code to a translated message in %s', async (language) => {
    const t = i18n.getFixedT(language)
    for (const code of specCodes) {
      const key = errorKey(new ApiError(400, code, 'x'))
      expect(key, code).not.toBe('common.errors.generic')
      expect(i18n.exists(key, { lng: language, fallbackLng: false }), `${code} in ${language}`).toBe(true)
      expect(t(key), code).not.toBe(key)
    }
  })

  it.each(['en', 'fr', 'ar'])('has a message for every backend field error in %s', (language) => {
    for (const key of validationKeys) expect(i18n.exists(key, { lng: language, fallbackLng: false }), `${key} in ${language}`).toBe(true)
  })

  it('falls back to the generic message for an unknown code', () => {
    expect(errorKey(new ApiError(400, 'SOMETHING_NEW', 'x'))).toBe('common.errors.generic')
    expect(errorKey(new Error('boom'))).toBe('common.errors.generic')
  })
})
