import { Marked } from 'marked'
import { describe, expect, it } from 'vitest'
import { safeAddress, safeAlt, safeLanguage, safeTitle } from '../src/editor/attributes.js'

const parser = new Marked({ gfm: true })
const inline = markdown => parser.Lexer.lexInline(markdown, parser.defaults)

describe('safeTitle', () => {
  it('escapes what would end the quoted title or start a tag', () => {
    expect(safeTitle('a "b" <c>')).toBe(String.raw`a \"b\" \<c\>`)
  })

  it('writes the title on one line', () => {
    expect(safeTitle('x\n  y')).toBe('x y')
  })

  it('doubles a backslash that would escape the next character, or the closing quote', () => {
    expect(safeTitle('back\\')).toBe('back\\\\')
    expect(safeTitle(String.raw`a\*b`)).toBe(String.raw`a\\*b`)
  })

  it('leaves an empty value as it is', () => {
    expect(safeTitle('')).toBe('')
    expect(safeTitle(null)).toBeNull()
  })
})

describe('safeAlt', () => {
  it('escapes brackets and angle brackets', () => {
    expect(safeAlt('a]b[')).toBe(String.raw`a\]b\[`)
    expect(safeAlt('<img>')).toBe(String.raw`\<img\>`)
  })

  it('escapes a backtick only when it has no partner', () => {
    expect(safeAlt('x `y')).toBe(String.raw`x \`y`)
    expect(safeAlt('x `y` z')).toBe('x `y` z')
  })

  it('keeps an escape that is already there', () => {
    expect(safeAlt(String.raw`a\]b`)).toBe(String.raw`a\]b`)
  })

  it('writes the description on one line', () => {
    expect(safeAlt('l1\nl2')).toBe('l1 l2')
    expect(safeAlt(null)).toBeNull()
  })

  it('cannot end the description early or leave HTML in the picture', () => {
    for (const hostile of ['a](javascript:alert(1)) <img src=x onerror=1>', '`]( x', '*]*<b>', 'x]\n[y']) {
      const [token] = inline(`![${safeAlt(hostile)}](u "${safeTitle(hostile)}")`)

      expect(token.type).toBe('image')
      expect(token.href).toBe('u')
      expect(token.raw).toBe(`![${safeAlt(hostile)}](u "${safeTitle(hostile)}")`)
    }
  })
})

describe('safeAddress', () => {
  it('leaves a plain address alone', () => {
    expect(safeAddress('plain')).toBe('plain')
    expect(safeAddress('https://example.com/a?b=1')).toBe('https://example.com/a?b=1')
  })

  it('wraps an address with spaces or parentheses in angle brackets', () => {
    expect(safeAddress('a b')).toBe('<a b>')
    expect(safeAddress('a(b)')).toBe('<a(b)>')
    expect(safeAddress('http://x/y z')).toBe('<http://x/y z>')
  })

  it('percent-encodes angle brackets, control characters and a trailing backslash', () => {
    expect(safeAddress('<x>')).toBe('<%3Cx%3E>')
    expect(safeAddress('a\nb')).toBe('a%0Ab')
    expect(safeAddress('a\\')).toBe('a%5C')
  })

  it('keeps the link when the address is read back', () => {
    for (const address of ['a b', 'a(b)', 'http://x/y z', 'a)b']) {
      const [token] = inline(`[t](${safeAddress(address)})`)

      expect(token.type).toBe('link')
      expect(token.tokens.map(part => part.type)).toEqual(['text'])
    }
  })
})

describe('safeLanguage', () => {
  it('keeps the first word, without characters that would end the fence line', () => {
    expect(safeLanguage('js x')).toBe('js')
    expect(safeLanguage('a`b')).toBe('a')
    expect(safeLanguage('c++<x>')).toBe('c++')
  })

  it('accepts a missing language', () => {
    expect(safeLanguage('')).toBe('')
    expect(safeLanguage(null)).toBe('')
  })
})
