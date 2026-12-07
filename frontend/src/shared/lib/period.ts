/** The real clock, as ISO text. */
export const nowIso = () => new Date().toISOString()

export type Period = 'today' | 'last7' | 'last14' | 'last30' | 'thisMonth' | 'thisYear' | 'allTime'

// "2026-10-17" in Tunisia time, so a period starts at local midnight.
export const tunisDay = (iso: string) => new Intl.DateTimeFormat('en-CA', { timeZone: 'Africa/Tunis' }).format(new Date(iso))

/** Whether a row's time falls in the period, counted in Tunisia calendar days back from now. */
export function inPeriod(iso: string, period: Period, now: string) {
  const day = tunisDay(iso)
  const today = tunisDay(now)
  // A row newer than now (a clock a little ahead of this one) counts as today.
  const daysAgo = Math.max(0, (Date.parse(today) - Date.parse(day)) / 86_400_000)
  switch (period) {
    case 'today':
      return daysAgo === 0
    case 'last7':
      return daysAgo >= 0 && daysAgo < 7
    case 'last14':
      return daysAgo >= 0 && daysAgo < 14
    case 'last30':
      return daysAgo >= 0 && daysAgo < 30
    case 'thisMonth':
      return day >= today ? true : day.slice(0, 7) === today.slice(0, 7)
    case 'thisYear':
      return day >= today ? true : day.slice(0, 4) === today.slice(0, 4)
    case 'allTime':
      return true
  }
}

/** The API's from/to (Tunis days, both included) for a period ending today; none for all time. */
export function periodRange(period: Period, now = new Date()): { from?: string; to?: string } {
  const to = tunisDay(now.toISOString())
  const back = (days: number) => new Date(Date.parse(to) - days * 86_400_000).toISOString().slice(0, 10)
  switch (period) {
    case 'today':
      return { from: to, to }
    case 'last7':
      return { from: back(6), to }
    case 'last14':
      return { from: back(13), to }
    case 'last30':
      return { from: back(29), to }
    case 'thisMonth':
      return { from: `${to.slice(0, 7)}-01`, to }
    case 'thisYear':
      return { from: `${to.slice(0, 4)}-01-01`, to }
    case 'allTime':
      return {}
  }
}
