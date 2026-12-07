import { expect, it } from 'vitest'
import { en } from './en'
import { fr } from './fr'

// There are no plural rules (docs/architecture.md, Conventions): "{{count}} players" reads "1 players".
it('puts no count before a plural noun', () => {
  const found: string[] = []
  const walk = (node: unknown, path: string) => {
    if (typeof node === 'string') {
      if (/\{\{count\}\}(?: \p{L}+)? \p{L}+[sx]\b/u.test(node)) found.push(`${path}: ${node}`)
    } else if (node && typeof node === 'object') {
      for (const [k, v] of Object.entries(node)) walk(v, `${path}.${k}`)
    }
  }
  walk(en, 'en')
  walk(fr, 'fr')
  expect(found).toEqual([])
})
