import { z } from 'zod'

// Same-origin: the session lives in an httpOnly cookie set by the API, so the app never touches a token.
export const API_BASE = '/api'

const errorBodySchema = z.object({
  code: z.string(),
  message: z.string(),
  details: z.unknown().optional(),
})

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details: unknown

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

/** The API answered that this device is not signed in (never was, signed out, or reset). */
export const isUnauthenticated = (error: unknown) => error instanceof ApiError && error.code === 'UNAUTHENTICATED'

/** The message for each API error code (backend spec §8.2), plus NETWORK for a request that never arrived. */
const errorKeys = {
  NETWORK: 'common.errors.network',
  UNAUTHENTICATED: 'common.errors.unauthenticated',
  INVALID_CREDENTIALS: 'common.errors.invalidCredentials',
  TOTP_REQUIRED: 'common.errors.totpRequired',
  MUST_CHANGE_PASSWORD: 'common.errors.mustChangePassword',
  DEVICE_IN_USE: 'common.errors.deviceInUse',
  TURNSTILE_FAILED: 'common.errors.turnstileFailed',
  FORBIDDEN: 'common.errors.forbidden',
  NOT_FOUND: 'common.errors.notFound',
  VALIDATION: 'common.errors.validation',
  IDEMPOTENCY_KEY_REQUIRED: 'common.errors.idempotencyKeyRequired',
  IDEMPOTENCY_MISMATCH: 'common.errors.idempotencyMismatch',
  IN_PROGRESS: 'common.errors.inProgress',
  CONFLICT: 'common.errors.conflict',
  INSUFFICIENT_FUNDS: 'common.errors.insufficientFunds',
  LIMIT_REACHED: 'common.errors.limitReached',
  MAX_WINNINGS: 'common.errors.maxWinnings',
  MONTHLY_MAX_REACHED: 'common.errors.monthlyMaxReached',
  DEBT_OUTSTANDING: 'common.errors.debtOutstanding',
  ON_BREAK: 'common.errors.onBreak',
  SELF_EXCLUDED: 'common.errors.selfExcluded',
  PRICE_CHANGED: 'common.errors.priceChanged',
  MARKET_SUSPENDED: 'common.errors.marketSuspended',
  BET_SETTLED: 'common.errors.betSettled',
  CODE_INVALID: 'common.errors.codeInvalid',
  CODE_EXPIRED: 'common.errors.codeExpired',
  CODE_LOCKED: 'common.errors.codeLocked',
  RATE_LIMITED: 'common.errors.rateLimited',
  PROVIDER_UNAVAILABLE: 'common.errors.providerUnavailable',
  INTERNAL: 'common.errors.internal',
} as const

/** Translation key of the message to show a person for any failed call (pass `{ brand }` for the network one). */
export function errorKey(error: unknown) {
  if (error instanceof ApiError && Object.hasOwn(errorKeys, error.code)) return errorKeys[error.code as keyof typeof errorKeys]
  return 'common.errors.generic' as const
}

type RequestOptions = {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
  /** For money-moving calls: one UUID per user action (crypto.randomUUID()), reused when that action is retried. */
  idempotencyKey?: string
}

/**
 * Calls the API and validates the response against `schema`, so a contract change fails loudly here
 * instead of showing wrong numbers on screen. Pass `z.null()` for endpoints that answer 204.
 */
export async function apiRequest<S extends z.ZodType>(
  path: string,
  schema: S,
  { method = 'GET', body, signal, idempotencyKey }: RequestOptions = {},
): Promise<z.output<S>> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey
  let response: Response
  try {
    response = await fetch(API_BASE + path, {
      method,
      signal,
      credentials: 'include',
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (error) {
    if (signal?.aborted) throw error
    throw new ApiError(0, 'NETWORK', 'The request did not reach the server.')
  }

  const data: unknown = response.status === 204 ? null : await response.json().catch(() => null)

  if (!response.ok) {
    const parsed = errorBodySchema.safeParse(data)
    if (parsed.success) throw new ApiError(response.status, parsed.data.code, parsed.data.message, parsed.data.details)
    throw new ApiError(response.status, 'UNKNOWN', 'Something went wrong. Try again.')
  }

  return schema.parse(data)
}
