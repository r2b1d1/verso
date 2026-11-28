import { describe, expect, it } from 'vitest'
import { findLoss, roundTrip } from '@/editor/guard'
import { joinDocument, splitDocument } from '@/editor/markdown'
import { resolveImage } from '@/editor/paths'

const safe = {
  'empty': '',
  'headings and marks': '# Title\n\nSome **bold**, *italic*, ~~gone~~ and `code`.\n\n## Two\n',
  'other list markers': '* one\n* two\n    * nested\n\n1) first\n2) second\n',
  'loose list': '- one\n\n- two\n',
  'ordered start': '3. three\n4. four\n',
  'task list': '- [ ] open\n- [x] done\n',
  'code block': '```js\nconst a = "<b>" && 1\n\n\n```\n',
  'indented code': '    plain code\n',
  'table': '| a | b |\n|---|---|\n| 1 | 2 |\n',
  'aligned table': '| a | b | c |\n|:--|:-:|--:|\n| 1 | **2** | `3` |\n',
  'links': '[a link](https://example.com "T") and <https://example.org>\n',
  'reference link': '[a][ref]\n\n[ref]: https://example.com\n',
  'images': '![alt](img/a%20b.png "title") in text ![two](b.png)\n',
  'linked images': '[![badge](https://x.test/b.svg)](https://x.test) [![b](b.png "i")](c.md "l")\n',
  'quote and rule': '> quoted\n> more\n\n---\n\ntext\n',
  'hard break': 'one  \ntwo\n',
  'special characters': 'a < b & c > d, 2 * 3, snake_case_name\n',
  'footnote syntax in code': 'Write `[^1]` for a note.\n',
}

const lossy = {
  'comment': 'text\n\n<!-- keep me -->\n',
  'leading comment': '<!-- keep me -->\n\ntext\n',
  'inline comment': 'before <!-- hidden --> after\n',
  'html block': '<details><summary>More</summary>\n\nhidden\n\n</details>\n',
  'html attributes': '<img src="a.png" width="40">\n',
  'html inline': 'press <kbd>Ctrl</kbd>\n',
  'html wrapper': '<p align="center">centered</p>\n',
  'footnote': 'text[^1]\n\n[^1]: note\n',
  'unused definition': 'text\n\n[unused]: https://example.com\n',
  'link around image and text': '[![i](a.png) text](https://x.test)\n',
  'definition comment': '[//]: # (a note)\n\ntext\n',
}

describe('guard', () => {
  it.each(Object.entries(safe))('accepts %s', (_, body) => {
    expect(findLoss(body), roundTrip(body)).toBeNull()
  })

  it.each(Object.entries(lossy))('protects %s', (_, body) => {
    expect(findLoss(body), roundTrip(body)).not.toBeNull()
  })

  it('does not check very large files', () => {
    expect(findLoss('a'.repeat(600_000))).toBe('large')
  })

  it('settles: a second save changes nothing more', () => {
    for (const body of Object.values(safe)) {
      const once = roundTrip(body)

      expect(roundTrip(once)).toBe(once)
    }
  })

  it('separates a table by single blank lines', () => {
    expect(roundTrip('a\n\n| h |\n|---|\n| 1 |\n\nb\n')).not.toContain('\n\n\n')
  })

  it('adds no empty paragraph after a final table or code block', () => {
    expect(roundTrip(safe.table)).not.toContain('&nbsp;')
    expect(roundTrip(safe['code block'])).not.toContain('&nbsp;')
  })
})

describe('frontmatter', () => {
  it.each([
    ['---\ntitle: x\n---\n\n# Body\n', '---\ntitle: x\n---\n\n'],
    ['+++\na = 1\n+++\nBody', '+++\na = 1\n+++\n'],
    ['---\ntitle: x\n---', '---\ntitle: x\n---'],
    ['---\n---\nBody', '---\n---\n'],
    ['---\n\nafter a rule\n\n---\n', ''],
    ['# No frontmatter\n\n---\na: 1\n---\n', ''],
    ['---\nnever closed\n', ''],
  ])('splits %j', (text, front) => {
    const parts = splitDocument(text)

    expect(parts.front).toBe(front)
    expect(joinDocument(parts.front, parts.body)).toBe(text)
  })

  it('keeps a new body off the closing line', () => {
    expect(joinDocument('---\na: 1\n---', 'new')).toBe('---\na: 1\n---\nnew')
  })
})

describe('image paths', () => {
  const asset = path => `/api/asset?${new URLSearchParams({ path })}`

  it.each([
    ['docs/a.md', 'i.png', asset('docs/i.png')],
    ['docs/a.md', './img/i%20j.png?v=1#x', asset('docs/img/i j.png')],
    ['docs/deep/a.md', '../../i.png', asset('i.png')],
    ['docs/a.md', '/i.png', asset('i.png')],
    ['a.md', '../outside.png', ''],
    ['a.md', '%2e%2e/outside.png', ''],
    ['a.md', 'https://x.test/i.png', 'https://x.test/i.png'],
    ['a.md', '//x.test/i.png', '//x.test/i.png'],
    ['a.md', '', ''],
  ])('%s + %s', (doc, src, expected) => {
    expect(resolveImage(doc, src)).toBe(expected)
  })
})
