import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { TrendChart } from './TrendChart'

// The gaming report's trend (casino extras, piece 6), as the browser check of 2026-11-30 found it: 17–30 Nov with
// one busy day and a jackpot day (stakes 2 TND, wins 402 TND).
const day = (d: number, stakes = 0, wins = 0) => ({ date: `2026-11-${d}`, stakesMillimes: stakes, winsMillimes: wins, ggrMillimes: stakes - wins })
const points = Array.from({ length: 14 }, (_, i) => (i === 9 ? day(26, 340_000, 342_875) : i === 13 ? day(30, 2_000, 402_000) : day(17 + i)))

function labels() {
  const { container } = render(<TrendChart unit="day" points={points} />)
  const texts = [...container.querySelectorAll('svg text')].map((t) => t.textContent!)
  return { container, dates: texts.filter((s) => s.includes('Nov')), axis: texts.filter((s) => !s.includes('Nov')).map((s) => Number(s.replace('−', '-').replaceAll(',', ''))) }
}

describe('TrendChart', () => {
  it('labels the money axis in round, even steps with zero among them', () => {
    const { axis } = labels()
    expect(axis).toContain(0)
    expect(axis).not.toContain(1)
    const steps = new Set(axis.slice(1).map((v, i) => v - axis[i]!))
    expect(steps.size).toBe(1)
    expect([...steps][0]! % 250).toBe(0)
  })

  it('labels today and never two neighbouring days', () => {
    const { dates } = labels()
    expect(dates).toContain('30 Nov')
    expect(dates).not.toContain('29 Nov')
  })

  it('keeps its text readable on a phone: the chart scrolls sideways instead of shrinking', () => {
    const { container } = labels()
    const svg = container.querySelector('svg')!
    expect(svg.parentElement!.className).toMatch(/min-w-\[/)
    expect(svg.parentElement!.parentElement!.className).toMatch(/overflow-x-auto/)
  })
})
