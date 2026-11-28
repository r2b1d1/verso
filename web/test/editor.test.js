import { Editor } from '@tiptap/core'
import { describe, expect, it } from 'vitest'
import { createExtensions } from '@/editor/extensions'
import { findLoss, roundTrip, shape } from '@/editor/guard'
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
  'links': '[a link](https://example.com "T") and https://example.org/a_b_c?x=1&y=2 or www.example.com\n',
  'images': '![alt](img/a%20b.png "title") in text ![two](b.png)\n',
  'linked images': '[![badge](https://x.test/b.svg)](https://x.test) [![b](b.png "i")](c.md "l")\n',
  'quote and rule': '> quoted\n> more\n\n---\n\ntext\n',
  'hard break': 'one  \ntwo\n',
  'special characters': 'a < b & c > d, 2 * 3, snake_case_name\n',
  'ampersand and arrow': 'R&D: a -> b\n',
  'github alert': '> [!NOTE]\n> Read this.\n',
  'wikilink': 'See [[Other Page]] and [brackets].\n',
  'math': 'Value $x_1$ and $a_b$, cost $5.\n',
  'tilde and backslash': 'About ~5 in C:\\Users\\me\n',
  'deliberate escapes': '\\*not emphasis\\* here\n',
  'bare address in emphasis': '*See https://example.com/x_y*\n',
  'continuation lines': '1. First line\n   second [line](b.md)\n\n- item\n  more\n',
  'fence inside a fence': '````markdown\n```mermaid\nA-->B\n```\n````\n',
  'escaped entity': 'write \\&amp; literally\n',
  'footnote syntax in code': 'Write `[^1]` for a note.\n',
}

const lossy = {
  'angle address': '<https://example.org>\n',
  'reference link': '[a][ref]\n\n[ref]: https://example.com\n',
  'definition comment beside an anchor link': '[note]: # (keep me)\n\ntext [top](#)\n',
  'character entity': 'a &copy; b &amp; c\n',
  'needless escape': 'a\\_b\n',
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

  // The promise: editing one place leaves everything else as it was written,
  // or the file is not offered as rich text.
  it.each(Object.entries({ ...safe, ...lossy }))('never silently rewrites %s after an unrelated edit', (_, body) => {
    if (findLoss(body))
      return
    const editor = new Editor({ extensions: createExtensions('a.md'), content: `${body}\nlast`, contentType: 'markdown' })
    editor.commands.insertContentAt(editor.state.doc.content.size - 1, ' edited')
    const saved = editor.getMarkdown()
    editor.destroy()

    expect(saved.endsWith('last edited')).toBe(true)
    expect(shape(saved)).toBe(shape(`${body}\nlast edited`))
  })

  it('writes special text exactly as it was', () => {
    for (const name of ['ampersand and arrow', 'github alert', 'wikilink', 'math', 'tilde and backslash', 'bare address in emphasis', 'deliberate escapes', 'fence inside a fence', 'special characters']) {
      const body = safe[name].replace(/\n$/, '')

      expect(roundTrip(body), name).toBe(body)
    }
  })

  it('still escapes text that would otherwise turn into formatting', () => {
    for (const text of ['*a*', '_a_', '`a`', '[a](b)', '<b>x</b>', '&copy;', 'a*', '~~x~~', '![i](x)']) {
      const editor = new Editor({ extensions: createExtensions(), content: { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] } })
      const markdown = editor.getMarkdown()
      editor.commands.setContent(markdown, { contentType: 'markdown' })

      expect(editor.state.doc.textContent, markdown).toBe(text)
      expect(editor.state.doc.firstChild.firstChild.marks, markdown).toHaveLength(0)
      editor.destroy()
    }
  })

  it('settles: a second save changes nothing more', () => {
    for (const body of Object.values(safe)) {
      const once = roundTrip(body)

      // Spaces before a continued line may move; nothing else, however often.
      const twice = roundTrip(once)
      expect(shape(twice), body).toBe(shape(body))
      expect(shape(roundTrip(twice)), body).toBe(shape(body))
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
    ['---\n\ntitle: x\ntags: [a]\n---\n\nBody', '---\n\ntitle: x\ntags: [a]\n---\n\n'],
    ['---\n\n# comment\nkey: v\n---\n', '---\n\n# comment\nkey: v\n---\n'],
    ['+++\n\na = 1\n+++\n', '+++\n\na = 1\n+++\n'],
    ['---\n\n# Heading\n\ntext: after\n\nmore\n\n---\n', '---\n\n# Heading\n\ntext: after\n\nmore\n\n---\n'],
    ['---\n\nSee https://x.test\n---\n', ''],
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
