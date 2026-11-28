import { describe, expect, it } from 'vitest'
import { readCode } from '@/editor/session'

const origin = 'https://127.0.0.1:63827'
const code = 'ABCDEFGHIJKLMNOPQRSTUVWX23'

describe('sign-in address', () => {
  it.each([
    [`${origin}/#code=${code}`, { code }],
    [`  ${origin}/#code=${code}\n`, { code }],
    [code, { code }],
    [`https://127.0.0.1:63828/#code=${code}`, { problem: 'elsewhere' }],
    [`http://127.0.0.1:63827/#code=${code}`, { problem: 'elsewhere' }],
    [`https://evil.test/#code=${code}`, { problem: 'elsewhere' }],
    [`${origin}/`, { problem: 'format' }],
    ['hello', { problem: 'format' }],
    ['', { problem: 'format' }],
    [null, { problem: 'format' }],
  ])('reads %j', (input, expected) => {
    expect(readCode(input, origin)).toEqual(expected)
  })
})
