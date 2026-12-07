/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
import type { z } from 'zod'
import { deviceConflictSchema, passwordResetSchema, sessionSchema } from '@/features/auth/api'
import { examples as mockExamples } from '@/mocks/examples.gen'
import * as generated from './generated/zod.gen'
import { fromMillimes, toMillimes } from './money'

// The backend contract (source of truth). Its examples must keep parsing with the schemas the app already uses.
// Read from disk: Vitest runs from frontend/, and Vite refuses ?raw imports from outside the app.
const spec = parse(readFileSync(resolve(process.cwd(), '../backend/api/openapi.yaml'), 'utf8'))

type Example = { value?: unknown; $ref?: string }
const example = (path: string, method: string, status: string, name: string): unknown => {
  const found: Example = spec.paths[path][method].responses[status].content['application/json'].examples[name]
  return (found.$ref ? (spec.components.examples[found.$ref.split('/').pop()!] as Example) : found).value
}

describe('backend contract', () => {
  it('session examples parse with sessionSchema', () => {
    expect(sessionSchema.parse(example('/session', 'get', '200', 'player'))).toMatchObject({ role: 'player' })
    expect(sessionSchema.parse(example('/auth/login', 'post', '200', 'player'))).toMatchObject({ accountId: 'PL-1002' })
  })

  it('the DEVICE_IN_USE example parses with deviceConflictSchema', () => {
    const problem = example('/auth/login', 'post', '409', 'deviceInUse') as { code: string; details: unknown }
    expect(problem.code).toBe('DEVICE_IN_USE')
    expect(deviceConflictSchema.parse(problem.details).activeDevice.place).toBe('Tunis')
  })

  it('the password reset example parses with passwordResetSchema', () => {
    expect(passwordResetSchema.parse(example('/auth/password-reset-requests', 'post', '202', 'accepted')).reference).toBe('PW-0418')
  })
})

describe('office contract', () => {
  type Operation = { operationId: string; responses: Record<string, { content?: Record<string, { examples?: Record<string, Example> }> }> }
  const operations = Object.entries(spec.paths as Record<string, Record<string, Operation>>).flatMap(([path, item]) =>
    Object.entries(item).map(([method, op]) => ({ key: `${method.toUpperCase()} ${path}`, op })),
  )
  const success = (op: Operation) => Object.entries(op.responses).find(([status, r]) => status.startsWith('2') && r.content?.['application/json']?.examples)

  // The office pages parse answers with the generated schemas (features/office/queries.ts); every example must too.
  it.each(operations.filter(({ key, op }) => key.includes(' /office/') && success(op)).map(({ key, op }) => [key, op] as const))(
    '%s: every success example parses with its generated schema',
    (_, op) => {
      const name = `z${op.operationId[0]!.toUpperCase()}${op.operationId.slice(1)}Response` as keyof typeof generated
      const schema = generated[name] as z.ZodType
      expect(schema, name).toBeDefined()
      const [status, response] = success(op)!
      for (const [label, found] of Object.entries(response.content!['application/json']!.examples!)) {
        const value = found.$ref ? (spec.components.examples[found.$ref.split('/').pop()!] as Example).value : found.value
        expect(schema.safeParse(value).error, `${op.operationId} ${status} ${label}`).toBeUndefined()
      }
    },
  )

  it('the mock API answers with the current contract examples (run npm run gen:api after changing openapi.yaml)', () => {
    for (const { key, op } of operations) {
      const found = success(op)
      if (!found) continue
      const [status, response] = found
      const first = Object.values(response.content!['application/json']!.examples!)[0]!
      const value = first.$ref ? (spec.components.examples[first.$ref.split('/').pop()!] as Example).value : first.value
      expect(mockExamples[key as keyof typeof mockExamples], key).toEqual({ status: Number(status), body: value })
    }
  })
})

describe('money', () => {
  it('converts between millimes and TND', () => {
    expect(fromMillimes(toMillimes(1250.5))).toBe(1250.5)
    expect(toMillimes(0.001)).toBe(1)
    expect(toMillimes(12.345)).toBe(12345)
    expect(fromMillimes(49880)).toBe(49.88)
  })
})
