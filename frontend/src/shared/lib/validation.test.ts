import { describe, expect, it } from 'vitest'
import { ageOn, mobileSchema } from './validation'

describe('ageOn', () => {
  const day = '2026-10-17T12:00:00Z'
  it('counts whole years, turning over on the birthday', () => {
    expect(ageOn('17 / 10 / 2008', day)).toBe(18)
    expect(ageOn('18/10/2008', day)).toBe(17)
    expect(ageOn('12 / 03 / 1998', day)).toBe(28)
  })
  it.each(['', '31/02/2000', '12/13/1998', 'abc', '1/1/1800'])('rejects "%s"', (typed) => expect(ageOn(typed, day)).toBeNull())
})

describe('mobileSchema', () => {
  it.each(['20 123 456', '20123456', '+216 20 123 456', '0021620123456', ' 20-123-456 ', '20.123.456'])('reads "%s" as +21620123456', (typed) => {
    expect(mobileSchema.parse(typed)).toBe('+21620123456')
  })

  it.each(['', '2012345', '201234567', 'abcdefgh', '+33 6 12 34 56 78'])('rejects "%s"', (typed) => {
    expect(mobileSchema.safeParse(typed).success).toBe(false)
  })
})
