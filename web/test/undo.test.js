import { describe, expect, it } from 'vitest'
import { renderDelta } from '@/editor/delta'
import { changesOf } from '@/editor/undo'

const count = result => new Set(result.ops.filter(op => op.type !== 'same').map(op => op.change)).size

// Undoing every change, one at a time, must give the old text back byte for byte.
function undoAll(before, after) {
  let text = after
  for (let step = 0; step < 50 && text !== before; step++)
    text = changesOf(before, text).undo(0)

  return text
}

const before = '# Plan\n\nFirst  paragraph.\n\n\n- one\n- two\n- three\n\n```js\nlet a = 1\n```\n\nLast.\n'

describe('undoing one change', () => {
  const cases = {
    'an edited paragraph': before.replace('First  paragraph.', 'Another one.'),
    'an added paragraph': before.replace('Last.', 'New.\n\nLast.'),
    'a removed code block': before.replace('```js\nlet a = 1\n```\n\n', ''),
    'an edited list item': before.replace('- two', '- TWO'),
    'an added item': before.replace('- two\n', '- two\n- extra\n'),
    'text at the end': `${before}\nMore.\n`,
    'text at the start': `Intro.\n\n${before}`,
    'all of it': 'Something else\n',
    'nothing left': '',
  }
  for (const [name, after] of Object.entries(cases)) {
    it(`gives the old text back: ${name}`, () => {
      expect(undoAll(before, after)).toBe(before)
    })
  }

  it('leaves the other changes and the rest of the file alone', () => {
    const after = before.replace('First  paragraph.', 'Changed.').replace('Last.', 'Final.')
    const result = changesOf(before, after)

    expect(count(result)).toBe(2)
    expect(result.undo(0)).toBe(before.replace('Last.', 'Final.'))
    expect(result.undo(1)).toBe(before.replace('First  paragraph.', 'Changed.'))
    expect(result.undo(2)).toBeNull()
  })

  it('keeps the frontmatter as it is now', () => {
    const was = '---\ntitle: a\n---\n\nOne.\n'
    const now = '---\ntitle: b\n---\n\nTwo.\n'

    expect(changesOf(was, now).undo(0)).toBe('---\ntitle: b\n---\n\nOne.\n')
  })

  it('has a button for each change, only when asked to', () => {
    const after = before.replace('First  paragraph.', 'Changed.').replace('Last.', 'Final.')
    const element = document.createElement('div')
    const got = []

    renderDelta(element, before, after, 'a.md')
    expect(element.querySelectorAll('.undo-change')).toHaveLength(0)
    renderDelta(element, before, after, 'a.md', text => got.push(text))
    const buttons = element.querySelectorAll('.undo-change')
    expect(buttons).toHaveLength(2)
    buttons[1].click()
    expect(got).toEqual([before.replace('First  paragraph.', 'Changed.')])
  })
})
