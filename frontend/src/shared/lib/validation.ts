import { z } from 'zod'

// Error messages in schemas are translation keys; fields show them with t().

/** Tunisian mobile as typed by a person ("20 123 456", "+216 20123456") → E.164 "+21620123456". */
export const mobileSchema = z
  .string()
  .transform((value) => value.replace(/[\s.-]/g, '').replace(/^(\+|00)216/, ''))
  .pipe(z.string().regex(/^\d{8}$/, 'common.validation.mobile'))
  .transform((digits) => `+216${digits}`)

/** Age in whole years on `today` for a date of birth typed as day / month / year ("12 / 03 / 1998"); null when it isn't a real date. */
export function ageOn(dob: string, today = new Date().toISOString()) {
  const [d, m, y] = dob.split('/').map((part) => Number(part.trim()))
  if (!d || !m || !y || y < 1900) return null
  const born = new Date(Date.UTC(y, m - 1, d))
  if (born.getUTCDate() !== d || born.getUTCMonth() !== m - 1) return null
  const now = new Date(today)
  const birthdayPassed = now.getUTCMonth() > m - 1 || (now.getUTCMonth() === m - 1 && now.getUTCDate() >= d)
  return now.getUTCFullYear() - y - (birthdayPassed ? 0 : 1)
}
