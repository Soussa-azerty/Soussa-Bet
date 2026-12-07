import { describe, expect, it } from 'vitest'
import { inPeriod, periodRange } from './period'

it('counts Tunisia calendar days back from now', () => {
  const now = '2026-10-17T18:30:00Z'
  // 23:30 UTC on the 16th is 00:30 on the 17th in Tunis.
  expect(inPeriod('2026-10-16T23:30:00Z', 'today', now)).toBe(true)
  expect(inPeriod('2026-10-16T22:30:00Z', 'today', now)).toBe(false)
  expect(inPeriod('2026-10-04T10:00:00Z', 'last14', now)).toBe(true)
  expect(inPeriod('2026-10-03T10:00:00Z', 'last14', now)).toBe(false)
  expect(inPeriod('2026-10-01T10:00:00Z', 'thisMonth', now)).toBe(true)
  expect(inPeriod('2026-09-30T10:00:00Z', 'thisMonth', now)).toBe(false)
  expect(inPeriod('2020-01-01T10:00:00Z', 'allTime', now)).toBe(true)
  // Newer than now.
  expect(inPeriod('2027-02-01T10:00:00Z', 'today', now)).toBe(true)
  expect(inPeriod('2027-02-01T10:00:00Z', 'thisMonth', now)).toBe(true)
})

describe('periodRange', () => {
  // 23:30 UTC on 16 Oct is 00:30 on 17 Oct in Tunis: the API's days are Tunis days.
  const now = new Date('2026-10-16T23:30:00Z')
  it.each([
    ['today', { from: '2026-10-17', to: '2026-10-17' }],
    ['last7', { from: '2026-10-11', to: '2026-10-17' }],
    ['last14', { from: '2026-10-04', to: '2026-10-17' }],
    ['thisMonth', { from: '2026-10-01', to: '2026-10-17' }],
    ['thisYear', { from: '2026-01-01', to: '2026-10-17' }],
    ['allTime', {}],
  ] as const)('%s', (period, range) => {
    expect(periodRange(period, now)).toEqual(range)
  })
})
