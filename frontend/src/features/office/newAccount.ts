import type { TFunction } from 'i18next'
import { ApiError, errorKey } from '@/shared/api/client'
import { amountError } from '@/shared/lib/amount'

export type NewAccountErrors = Partial<Record<string, string>>

/**
 * The checks every "create an account below me" form makes before calling the API (Create admin, Create super admin):
 * the named fields filled in, an 8-digit mobile, an 8-character password, and opening funds within the balance.
 */
export function checkNewAccount(
  t: TFunction,
  v: { required: Record<string, string>; mobile: string; password: string; opening: number; balance: number },
): NewAccountErrors {
  const found: NewAccountErrors = {}
  for (const [field, value] of Object.entries(v.required)) if (!value.trim()) found[field] = t('backOffice.required')
  if (!/^\d{8}$/.test(v.mobile.replace(/[\s.-]/g, ''))) found.mobile = t('common.validation.mobile')
  if (v.password.trim().length < 8) found.password = t('backOffice.passwordShort')
  const money = amountError(v.opening, v.balance)
  if (money) found.opening = t(money)
  return found
}

/** The API's refusal as field errors: VALIDATION details.fields, INSUFFICIENT_FUNDS on the opening funds, anything else on `form`. */
export function apiErrors(t: TFunction, error: unknown, openingField: string): NewAccountErrors {
  if (error instanceof ApiError && error.code === 'VALIDATION') {
    const fields = (error.details as { fields?: Record<string, string> } | undefined)?.fields ?? {}
    return Object.fromEntries(Object.entries(fields).map(([field, key]) => [field === openingField ? 'opening' : field, t(key, { defaultValue: t('common.errors.generic') })]))
  }
  if (error instanceof ApiError && error.code === 'INSUFFICIENT_FUNDS') return { opening: t('common.validation.tooMuch') }
  return { form: t(errorKey(error)) }
}
