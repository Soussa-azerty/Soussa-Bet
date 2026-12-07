import { expect, it } from 'vitest'
import { toCsv } from './csv'

it('quotes every cell and doubles inner quotes', () => {
  expect(toCsv([['When', 'Note'], ['17 Oct', 'Said "hi", left'], [1, -2.5]])).toBe('"When","Note"\r\n"17 Oct","Said ""hi"", left"\r\n"1","-2.5"')
})

it('exports text that starts like a formula as text, and leaves numbers as numbers', () => {
  expect(toCsv([['=HYPERLINK("http://x")', '+216 20', '@a', '-x', 'ok', -160_000]])).toBe(`"'=HYPERLINK(""http://x"")","'+216 20","'@a","'-x","ok","-160000"`)
})
