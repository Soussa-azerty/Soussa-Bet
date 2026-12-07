/** The decimal separator `locale` writes amounts with: "." (en) or "," (fr-TN, ar-TN). */
export const decimalSeparator = (locale: string): '.' | ',' =>
  new Intl.NumberFormat(locale).formatToParts(1.5).find((part) => part.type === 'decimal')?.value === ',' ? ',' : '.'

/**
 * Reads an amount as a person types it in any of our languages: "200,000" (en), "200 000,500" (fr), "200.000,500" (ar-TN), "50".
 * TND has 3 decimals (millimes), so "12.500" is ambiguous: a lone separator with 3 digits after it is the decimal point only when
 * it's the reader's `decimal`. With 1–2 digits after it, or when both separators appear, the last separator is the decimal point.
 * Any other separator groups thousands. NaN when there's no number or more than 3 decimals.
 */
export function parseAmount(text: string, decimal: '.' | ','): number {
  const compact = text.replace(/[\s  ]/g, '').replace('−', '-')
  const last = Math.max(compact.lastIndexOf(','), compact.lastIndexOf('.'))
  const separator = compact.charAt(last)
  const tail = compact.slice(last + 1)
  const both = compact.includes(',') && compact.includes('.')
  const lone = compact.indexOf(separator) === last
  const decimals = last >= 0 && /^\d+$/.test(tail) && (both || tail.length <= 2 || (lone && tail.length === 3 && separator === decimal))
  const whole = (decimals ? compact.slice(0, last) : compact).replace(/[.,]/g, '')
  const digits = decimals ? `${whole}.${tail}` : whole
  return /^-?\d+(\.\d{1,3})?$/.test(digits) ? Number(digits) : Number.NaN
}

/** A positive amount no larger than `max`; the error key to show otherwise, or null when it's fine. */
export function amountError(value: number, max = Infinity): 'common.validation.amount' | 'common.validation.tooMuch' | null {
  if (!Number.isFinite(value) || value <= 0) return 'common.validation.amount'
  if (value > max) return 'common.validation.tooMuch'
  return null
}
