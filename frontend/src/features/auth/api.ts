import { z } from 'zod'
import { ApiError, apiRequest, isUnauthenticated } from '@/shared/api/client'

export const roleSchema = z.enum(['owner', 'super_admin', 'admin', 'player'])
export type Role = z.infer<typeof roleSchema>

export const sessionSchema = z.object({
  accountId: z.string(),
  role: roleSchema,
  /** "SA-01 · Tunis North", "0142 · Ariana Soghra", or the player's full name. */
  name: z.string(),
  /** The account directly above this one in the tree; null for the owner. */
  parentName: z.string().nullable(),
})
export type Session = z.infer<typeof sessionSchema>

const deviceSchema = z.object({
  kind: z.enum(['phone', 'desktop']),
  label: z.string(),
  ip: z.string(),
})

/** `details` of a 409 DEVICE_IN_USE: the account is live on another device, so this sign-in was refused. */
export const deviceConflictSchema = z.object({
  activeDevice: deviceSchema.extend({ place: z.string().nullable(), since: z.iso.datetime({ offset: true }) }),
  thisDevice: deviceSchema.extend({ refusedAt: z.iso.datetime({ offset: true }) }),
  /** Present when the owner's rule is "sign the first device out": confirm with the SMS code. */
  takeoverChallengeId: z.string().optional(),
})
export type DeviceConflict = z.infer<typeof deviceConflictSchema>

/** `details` of a 401 TOTP_REQUIRED: whether the staff member still has to set up an authenticator. */
export const totpRequiredSchema = z.object({ enrolled: z.boolean() })

const totpEnrollmentSchema = z.object({ secret: z.string(), otpauthUri: z.string() })

// Why the last session ended, as the API said (401 details.reason), kept for the log-in page to explain.
const endedKey = 'sb:session-ended'
const endedReasons = ['IP_CHANGED', 'DEVICE_CHANGED', 'SIGNED_OUT_ELSEWHERE', 'EXPIRED'] as const
export type EndedReason = (typeof endedReasons)[number]

export function endedReason(): EndedReason | null {
  const reason = sessionStorage.getItem(endedKey)
  return endedReasons.find((r) => r === reason) ?? null
}
export const forgetEndedReason = () => sessionStorage.removeItem(endedKey)

export const passwordResetSchema = z.object({
  reference: z.string(),
  createdAt: z.iso.datetime({ offset: true }),
  maskedMobile: z.string(),
})

export async function getSession(): Promise<Session | null> {
  try {
    return await apiRequest('/session', sessionSchema)
  } catch (error) {
    if (isUnauthenticated(error)) {
      const reason = z.object({ reason: z.enum(endedReasons) }).safeParse((error as ApiError).details)
      if (reason.success) sessionStorage.setItem(endedKey, reason.data.reason)
      return null
    }
    // A sign-in stopped at the authenticator or new-password step counts as signed out: it starts again at log in.
    if (error instanceof ApiError && (error.code === 'TOTP_REQUIRED' || error.code === 'MUST_CHANGE_PASSWORD')) return null
    throw error
  }
}

export const login = (input: { mobile: string; password: string; remember: boolean; turnstileToken?: string }) =>
  apiRequest('/auth/login', sessionSchema, { method: 'POST', body: input })

export const confirmTotp = (code: string) => apiRequest('/auth/totp', sessionSchema, { method: 'POST', body: { code } })

export const enrollTotp = () => apiRequest('/office/me/totp/enroll', totpEnrollmentSchema, { method: 'POST' })

export const confirmTotpEnrollment = (code: string) =>
  apiRequest('/office/me/totp/confirm', sessionSchema, { method: 'POST', body: { code } })

export const takeOver = (input: { challengeId: string; code: string; remember: boolean }) =>
  apiRequest('/auth/device-takeover', sessionSchema, { method: 'POST', body: input })

export const changeOwnPassword = (newPassword: string) =>
  apiRequest('/auth/password', sessionSchema, { method: 'POST', body: { newPassword } })

export const logout = () => apiRequest('/auth/logout', z.null(), { method: 'POST' })

export const requestPasswordReset = (input: { mobile: string; turnstileToken?: string }) =>
  apiRequest('/auth/password-reset-requests', passwordResetSchema, { method: 'POST', body: input })
