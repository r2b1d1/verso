import { Marked } from 'marked'
import { describe, expect, it } from 'vitest'
import { escapeBlockStarts } from '../src/editor/blocks.js'
import { escapeText, isBareAddress } from '../src/editor/escaping.js'

const parser = new Marked({ gfm: true })
const blocks = markdown => parser.lexer(markdown).filter(token => token.type !== 'space')

describe('escapeText', () => {
  it('leaves plain words as they are', () => {
    expect(escapeText('R&D')).toBe('R&D')
    expect(escapeText('a_b')).toBe('a_b')
    expect(escapeText('http://a.b/c')).toBe('http://a.b/c')
  })

  it('escapes the delimiters that would pair up', () => {
    expect(escapeText('a*b*c')).toBe(String.raw`a\*b\*c`)
    expect(escapeText('*x*')).toBe(String.raw`\*x\*`)
  })

  it('escapes only what is needed in link and tag syntax', () => {
    expect(escapeText('[x](y)')).toBe(String.raw`[x](y\)`)
    expect(escapeText('<b>')).toBe(String.raw`\<b>`)
  })

  it('gives up on a text it cannot make safe, and on a very long one', () => {
    expect(escapeText('x', { required: [0] })).toBeNull()
    expect(escapeText('a'.repeat(20_001))).toBeNull()
  })

  it('reads back as the same text', () => {
    for (const text of ['a*b*c', '*x*', '~~x~~', '`code`', '[a]', '![i](u)', '<span>', 'a\\*b', '1) x', 'x_y_z']) {
      const written = escapeText(text)

      expect(written).not.toBeNull()
      expect(parser.parseInline(written).replace(/&#39;/g, '\'').replace(/&amp;/g, '&')).toBe(
        text.replace(/</g, '&lt;').replace(/>/g, '&gt;'),
      )
    }
  })
})

describe('isBareAddress', () => {
  it('accepts an address that reads as the same link', () => {
    expect(isBareAddress('http://a.b', 'http://a.b')).toBe(true)
  })

  it('refuses text that is not the address, or is written with angle brackets', () => {
    expect(isBareAddress('http://a.b', 'http://a.b/')).toBe(false)
    expect(isBareAddress('<http://a.b>', 'http://a.b')).toBe(false)
    expect(isBareAddress('', '')).toBe(false)
    expect(isBareAddress('a b', 'a b')).toBe(false)
  })
})

describe('escapeBlockStarts', () => {
  it('escapes a line that would start a block', () => {
    expect(escapeBlockStarts('- a')).toBe(String.raw`\- a`)
    expect(escapeBlockStarts('1. a')).toBe(String.raw`1\. a`)
    expect(escapeBlockStarts('# h')).toBe(String.raw`\# h`)
    expect(escapeBlockStarts('> q')).toBe(String.raw`\> q`)
    expect(escapeBlockStarts('---')).toBe(String.raw`\---`)
  })

  it('escapes a line that would turn the paragraph above into a heading, table or list', () => {
    expect(escapeBlockStarts('a\n===')).toBe('a\n\\===')
    expect(escapeBlockStarts('a\n- b')).toBe('a\n\\- b')
    expect(escapeBlockStarts('| a |\n| - |')).toBe('| a |\n\\| - |')
  })

  it('turns deep indentation into an entity, because a backslash cannot escape it', () => {
    expect(escapeBlockStarts('    code')).toBe('&#32;   code')
  })

  it('does not touch a text that is a paragraph already, and drops blank lines', () => {
    expect(escapeBlockStarts('plain\ntext')).toBe('plain\ntext')
    expect(escapeBlockStarts('a\n\nb')).toBe('a\nb')
  })

  it('always leaves one paragraph', () => {
    for (const text of ['- a\n- b', '1. x\n2. y', '# h\ntext', '> q', '```\ncode', '    code', 'a\n---', '* * *', '- [ ] t']) {
      const tokens = blocks(escapeBlockStarts(text))

      expect(tokens).toHaveLength(1)
      expect(tokens[0].type).toBe('paragraph')
    }
  })
})
