import { describe, expect, it } from 'vitest'
import { diffBlocks, diffLines, diffSequences, markdownBlocks, splitLines } from '../src/editor/diff'
import { markChangedWords } from '../src/editor/delta'

const show = ops => ops.map(op => ({ same: ' ', add: '+', del: '-' })[op.type] + op.value).join('|')

describe('diffSequences', () => {
  it('finds nothing in equal input', () => {
    expect(show(diffSequences(['a', 'b'], ['a', 'b']))).toBe(' a| b')
    expect(diffSequences([], [])).toEqual([])
  })

  it('shows additions and removals', () => {
    expect(show(diffSequences(['a'], ['a', 'b']))).toBe(' a|+b')
    expect(show(diffSequences(['a', 'b'], ['b']))).toBe('-a| b')
    expect(show(diffSequences([], ['x']))).toBe('+x')
    expect(show(diffSequences(['x'], []))).toBe('-x')
  })

  it('puts what was removed before what replaced it', () => {
    expect(show(diffSequences(['a', 'b', 'c'], ['a', 'B', 'c']))).toBe(' a|-b|+B| c')
    expect(show(diffSequences(['a', 'b', 'c', 'd'], ['a', 'X', 'Y', 'd']))).toBe(' a|-b|-c|+X|+Y| d')
  })

  it('keeps the common lines in the middle', () => {
    expect(show(diffSequences(['1', '2', '3', '4'], ['0', '2', '4', '5']))).toBe('-1|+0| 2|-3| 4|+5')
  })

  it('gives up exactness on huge input, but stays correct', () => {
    const a = Array.from({ length: 3000 }, (_, i) => `a${i}`)
    const b = Array.from({ length: 3000 }, (_, i) => `b${i}`)
    const ops = diffSequences(a, b)
    expect(ops.filter(op => op.type === 'del').map(op => op.value)).toEqual(a)
    expect(ops.filter(op => op.type === 'add').map(op => op.value)).toEqual(b)
  })
})

describe('lines and blocks', () => {
  it('splits text into lines without a phantom last line', () => {
    expect(splitLines('')).toEqual([])
    expect(splitLines('a\n')).toEqual(['a'])
    expect(splitLines('a\n\nb')).toEqual(['a', '', 'b'])
    expect(show(diffLines('a\nb\n', 'a\nc\n'))).toBe(' a|-b|+c')
  })

  it('cuts markdown into blocks that keep code and tables whole', () => {
    const text = '# Title\n\nSome text\nmore\n\n```js\nlet a\n\nlet b\n```\n\n- one\n- two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n'
    expect(markdownBlocks(text)).toEqual([
      '# Title',
      'Some text\nmore',
      '```js\nlet a\n\nlet b\n```',
      '- one',
      '- two',
      '| a | b |\n|---|---|\n| 1 | 2 |',
    ])
  })

  it('compares versions block by block', () => {
    const before = '# Plan\n\nfirst draft\n\n- item\n'
    const after = '# Plan\n\nsecond draft\n\n- item\n\nnew paragraph\n'
    expect(show(diffBlocks(before, after))).toBe(' # Plan|-first draft|+second draft| - item|+new paragraph')
  })

  it('pairs changed blocks, so a rewritten one is read next to its old text', () => {
    expect(show(diffBlocks('a\n\nb\n\nc\n', 'A\n\nB\n\nc\n'))).toBe('-a|+A|-b|+B| c')
    expect(show(diffBlocks('a\n', 'A\n\nB\n'))).toBe('-a|+A|+B')
  })

  it('treats everything as added for a first version and as removed for a deleted file', () => {
    expect(show(diffBlocks('', 'a\n\nb\n'))).toBe('+a|+b')
    expect(show(diffBlocks('a\n\nb\n', ''))).toBe('-a|-b')
  })
})

describe('changes within a list', () => {
  const before = '- keep this one\n- plan start and target dates for it\n- last one\n'
  const after = '- keep this one\n- plan start and target dates by the roadmap for it\n- last one\n'

  it('marks the item that changed, not the whole list', () => {
    expect(diffBlocks(before, after).map(op => op.type)).toEqual(['same', 'del', 'add', 'same'])
  })

  it('keeps the numbers of an ordered list', () => {
    expect(markdownBlocks('1. a\n1. b\n1. c\n')).toEqual(['1. a', '2. b', '3. c'])
  })

  it('marks the words that differ in an edited block, and none in another one', () => {
    const block = (text) => {
      const element = document.createElement('div')
      element.innerHTML = text
      return element
    }
    const words = element => [...element.querySelectorAll('.diff-word')].map(span => span.textContent)
    const old = block('<p>plan <b>target</b> dates for it</p>')
    const now = block('<p>plan <b>target</b> dates by the roadmap for it</p>')
    markChangedWords(old, now)
    expect(words(old)).toEqual([])
    expect(words(now)).toEqual(['by the roadmap'])

    const other = block('<p>something else entirely</p>')
    markChangedWords(block('<p>plan the dates</p>'), other)
    expect(words(other)).toEqual([])
  })
})
