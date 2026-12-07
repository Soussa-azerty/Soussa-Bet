import { describe, expect, it } from 'vitest'
import { reprice, slipTotals, togglePick, type Selection } from './slip'

const pick = (outcomeId: number, eventId: number, oddsCenti: number): Selection => ({
  outcomeId,
  eventId,
  oddsCenti,
  priceVersion: 1,
  pick: String(outcomeId),
  market: 'Match result',
  event: `Event ${eventId}`,
})
const home = pick(11, 1, 200)
const draw = pick(12, 1, 300)
const other = pick(21, 2, 150)

describe('bet slip', () => {
  it('adds a pick, swaps it for the same event’s other outcome, and takes it out on a second tap', () => {
    expect(togglePick([], home)).toEqual([home])
    expect(togglePick([home, other], draw)).toEqual([other, draw])
    expect(togglePick([home, other], home)).toEqual([other])
  })

  it('adds up a multiple and singles', () => {
    expect(slipTotals([home, other], 10, 'multiple')).toEqual({ multiple: true, totalStake: 10, totalOdds: 3, potentialReturn: 30 })
    expect(slipTotals([home, other], 10, 'singles')).toMatchObject({ multiple: false, totalStake: 20, potentialReturn: 35 })
    // One pick is a single whatever the switch says; a stake being typed counts as nothing.
    expect(slipTotals([home], 10, 'multiple')).toMatchObject({ multiple: false, totalStake: 10, potentialReturn: 20 })
    expect(slipTotals([home], Number.NaN, 'singles').potentialReturn).toBe(0)
  })

  it('takes newer prices, marks the moved ones, and ignores older or repeated versions', () => {
    const [moved, same] = reprice([home, other], [
      { outcomeId: 11, oddsCenti: 210, priceVersion: 2 },
      { outcomeId: 21, oddsCenti: 150, priceVersion: 2 }, // republished at a new version, same odds
    ])
    expect(moved).toMatchObject({ oddsCenti: 210, priceVersion: 2, changed: true })
    expect(same).toMatchObject({ oddsCenti: 150, priceVersion: 2 })
    expect(same?.changed).toBeFalsy()
    expect(reprice([moved!], [{ outcomeId: 11, oddsCenti: 190, priceVersion: 1 }])).toEqual([moved])
  })
})
