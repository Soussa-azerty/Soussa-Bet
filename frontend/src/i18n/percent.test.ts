import { expect, it } from 'vitest'
import { ar } from './ar'
import { en } from './en'
import { fr } from './fr'

// The user set every open percentage to 10 (2026-12-07); the other [PLACEHOLDERS] stay until they're decided.
it('leaves no percentage open', () => {
  expect(JSON.stringify({ en, fr, ar }).match(/[^"]*\[X\]\s*%[^"]*/g) ?? []).toEqual([])
})
