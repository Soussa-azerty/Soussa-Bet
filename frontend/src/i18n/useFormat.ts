import { useTranslation } from 'react-i18next'
import { decimalSeparator, parseAmount } from '@/shared/lib/amount'
import { isLanguage, languages } from '.'

// Every time is shown in Tunisia time, whatever the device clock says.
const timeZone = 'Africa/Tunis'

/** Numbers, money and dates in the reader's language. TND only: `cents` shows the 3 millime decimals; back-office totals stay in whole dinars; odds and RTP points pass `digits: 2`. */
export function useFormat() {
  const { t, i18n } = useTranslation()
  const { locale } = languages[isLanguage(i18n.language) ? i18n.language : 'en']
  const decimal = decimalSeparator(locale)

  const amount = (value: number, { cents = false, signed = false, digits = cents ? 3 : 0 }: { cents?: boolean; signed?: boolean; digits?: number } = {}) =>
    new Intl.NumberFormat(locale, {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
      signDisplay: signed ? 'exceptZero' : 'auto',
    })
      .format(value)
      .replace('-', '−')

  const dates = (options: Intl.DateTimeFormatOptions) => (iso: string) =>
    new Intl.DateTimeFormat(locale, { ...options, hourCycle: 'h23', timeZone }).format(new Date(iso))

  return {
    amount,
    /** A typed amount, read with this language's decimal separator: "12.500" is 12.5 in English but 12 500 in French and Arabic. */
    parse: (text: string) => parseAmount(text, decimal),
    /** Amount with the currency: "1,250.000 TND", "1.250,000 د.ت". */
    money: (value: number, options?: { cents?: boolean; signed?: boolean }) => `${amount(value, options)} ${t('common.tnd')}`,
    count: (value: number) => new Intl.NumberFormat(locale).format(value),
    /** 6.8 → "6.8%"; `digits` 2 for RTP ("96.00%") */
    percent: (value: number, digits = 1) =>
      new Intl.NumberFormat(locale, { style: 'percent', minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value / 100),
    /** "17 Oct, 18:47" */
    dateTime: dates({ day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit' }),
    /** "17 Oct 2026" */
    date: dates({ day: '2-digit', month: 'short', year: 'numeric' }),
    /** "17 Oct" */
    dayMonth: dates({ day: '2-digit', month: 'short' }),
    /** "18:47" */
    time: dates({ hour: '2-digit', minute: '2-digit' }),
  }
}
