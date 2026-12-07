import { describe, expect, it } from 'vitest'
import { languages } from '@/i18n'
import { amountError, decimalSeparator, parseAmount } from './amount'

describe('parseAmount', () => {
  it.each([
    // English: "." is the decimal point.
    ['50', '.', 50],
    ['50.00', '.', 50],
    ['12.500', '.', 12.5],
    ['200,000', '.', 200_000],
    ['200,000.50', '.', 200_000.5],
    ['1,250.500', '.', 1250.5],
    // French and Arabic (Tunisia): "," is the decimal point, so a lone "." with 3 digits groups thousands.
    ['12,500', ',', 12.5],
    ['200 000,50', ',', 200_000.5],
    ['200 000', ',', 200_000],
    ['200.000,50', ',', 200_000.5],
    ['200.000', ',', 200_000],
    ['1.250,500', ',', 1250.5],
    ['1,5', ',', 1.5],
    [' 12 ', ',', 12],
  ] as const)('%s with "%s" → %d', (text, decimal, value) => expect(parseAmount(text, decimal)).toBe(value))

  it.each(['', 'abc', '12a', '--3', '1,250.5555'])('%s is not an amount', (text) => expect(parseAmount(text, '.')).toBeNaN())

  // Inputs are prefilled with formatted amounts and read back, so every language must round-trip.
  it.each(Object.values(languages).map((l) => l.locale))('reads back what %s writes', (locale) => {
    const decimal = decimalSeparator(locale)
    for (const value of [0.5, 12.5, 20, 100.125, 1250.5, 200_000, 1_234_567.891]) {
      const written = new Intl.NumberFormat(locale, { minimumFractionDigits: 3, maximumFractionDigits: 3 }).format(value)
      expect(parseAmount(written, decimal)).toBe(value)
    }
    for (const value of [50, 1250, 200_000]) expect(parseAmount(new Intl.NumberFormat(locale).format(value), decimal)).toBe(value)
  })
})

describe('amountError', () => {
  it('wants a positive amount within the limit', () => {
    expect(amountError(Number.NaN)).toBe('common.validation.amount')
    expect(amountError(0)).toBe('common.validation.amount')
    expect(amountError(101, 100)).toBe('common.validation.tooMuch')
    expect(amountError(100, 100)).toBeNull()
  })
})
