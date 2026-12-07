/// <reference types="node" />
import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// What Workers Static Assets serves (plan Task 2.3): public/_headers, index.html and the self-hosted fonts.
const read = (path: string) => readFileSync(resolve(process.cwd(), path), 'utf8')

// `_headers` blocks: a path line, then indented `Name: value` lines.
const headerBlocks = (text: string) => {
  const blocks = new Map<string, Map<string, string>>()
  let current: Map<string, string> | undefined
  for (const line of text.split('\n')) {
    if (!line.trim() || line.trim().startsWith('#')) continue
    if (!/^\s/.test(line)) blocks.set(line.trim(), (current = new Map()))
    else {
      const [name = '', ...value] = line.trim().split(':')
      current?.set(name.trim().toLowerCase(), value.join(':').trim())
    }
  }
  return blocks
}

// Spec §10.3; frame-src 'self' is the fake aggregator's dev game page; the real aggregator's sources arrive with O4.
const csp =
  "default-src 'self'; script-src 'self' https://challenges.cloudflare.com; frame-src 'self' https://challenges.cloudflare.com; " +
  "connect-src 'self'; img-src 'self' data:; style-src 'self'; font-src 'self'; frame-ancestors 'none'; " +
  "base-uri 'none'; form-action 'self'"

describe('edge headers', () => {
  const blocks = existsSync(resolve(process.cwd(), 'public/_headers'))
    ? headerBlocks(read('public/_headers'))
    : new Map<string, Map<string, string>>()

  it('every page gets the spec security headers', () => {
    const all = blocks.get('/*')
    expect(all?.get('content-security-policy')).toBe(csp)
    expect(all?.get('x-content-type-options')).toBe('nosniff')
    expect(all?.get('referrer-policy')).toBe('strict-origin-when-cross-origin')
    expect(all?.get('permissions-policy')).toMatch(/camera=\(\)/)
  })

  it('pages revalidate and hashed assets are cached for a year', () => {
    expect(blocks.get('/*')?.get('cache-control')).toBe('no-cache')
    expect(blocks.get('/assets/*')?.get('! cache-control')).toBe('')
    expect(blocks.get('/assets/*')?.get('cache-control')).toBe('public, max-age=31536000, immutable')
  })
})

describe('self-hosted fonts', () => {
  it('index.html loads nothing from other origins and has no inline script or style', () => {
    const html = read('index.html')
    expect(html).not.toMatch(/https?:\/\//)
    expect(html).not.toMatch(/<script(?![^>]*\ssrc=)[^>]*>/)
    expect(html).not.toMatch(/<style|\sstyle=/)
  })

  it.each([
    ['Big Shoulders', '700 900'],
    ['Barlow', '400'],
    ['Barlow', '800'],
    ['Cairo', '400 900'],
  ])('%s %s has a local @font-face with font-display: swap', (family, weight) => {
    const faces = read('src/index.css').match(/@font-face\s*{[^}]*}/g) ?? []
    const face = faces.find((f) => f.includes(`font-family: "${family}"`) && f.includes(`font-weight: ${weight};`))
    expect(face).toContain('font-display: swap')
    const url = face?.match(/url\("([^"]+)"\)/)?.[1] ?? ''
    expect(url).toMatch(/^\.\/fonts\/.+\.woff2$/)
    expect(existsSync(resolve(process.cwd(), 'src', url))).toBe(true)
  })
})
