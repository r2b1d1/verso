// Editing and pasting change only what was typed, and no text is lost.
import { Editor } from '@tiptap/core'
import { describe, expect, it } from 'vitest'
import { createExtensions } from '@/editor/extensions'
import { findLoss, isFinal, shape } from '@/editor/guard'
import { literalOptions } from '@/editor/input'
import { sourceBlocks, writeDocument } from '@/editor/preserve'

// jsdom has no clipboard events; ProseMirror only needs one to exist.
globalThis.ClipboardEvent ??= class extends Event {}

function open(markdown) {
  const editor = new Editor({ ...literalOptions, extensions: createExtensions(), content: markdown, contentType: 'markdown' })
  const blocks = sourceBlocks(editor, markdown, editor.state.doc)

  return { editor, save: () => writeDocument(editor, editor.state.doc, blocks) }
}

// The position just after the first occurrence of text.
function after(editor, text) {
  let found
  editor.state.doc.descendants((node, pos) => {
    const at = node.isText ? node.text.indexOf(text) : -1
    if (at >= 0)
      found ??= pos + at + text.length
  })
  expect(found, text).toBeDefined()

  return found
}

const type = (editor, where, text) => editor.view.dispatch(editor.state.tr.insertText(text, after(editor, where)))

// A document with only these paragraphs must read back as the same text.
function readsBack(content) {
  const editor = new Editor({ extensions: createExtensions(), content: { type: 'doc', content } })
  const markdown = editor.getMarkdown()
  const again = new Editor({ extensions: createExtensions(), content: markdown, contentType: 'markdown' })

  return { markdown, expected: editor.getJSON(), actual: again.getJSON() }
}

const paragraph = (...content) => ({ type: 'paragraph', content })
const text = (value, ...marks) => ({ type: 'text', text: value, ...(marks.length ? { marks } : {}) })

describe('table rows with extra cells', () => {
  const lost = {
    'unescaped pipe': '| cmd | note |\n|---|---|\n| grep ERR app.log |wc -l | count |\n',
    'extra cell': '| a |\n|---|\n| 1 | DO NOT RUN ON PRIMARY |\n',
    'without outer pipes': 'a | b\n--|--\n1 | 2 | 3\n',
    'in a quote': '> | a |\n> |---|\n> | 1 | 2 |\n',
    'in a list': '- item\n\n  | a |\n  |---|\n  | 1 | 2 |\n',
    'pipe in code': '| a | b |\n|---|---|\n| `x|y` | z |\n',
    'windows line ends': '| a |\r\n|---|\r\n| 1 | 2 |\r\n',
    'with a footnote': 'x[^1]\n\n| a |\n|---|\n| 1 | 2 |\n\n[^1]: y\n',
    'in a very large file': `| a |\n|---|\n| 1 | 2 |\n\n${'word '.repeat(110_000)}\n`,
  }

  it.each(Object.entries(lost))('refuses rich editing: %s', (_, body) => {
    expect(findLoss(body)).toBe('cells')
    expect(isFinal(findLoss(body))).toBe(true)
  })

  it.each([
    '| a | b |\n|---|---|\n| 1 |\n',
    '| a | b |\n|---|---|\n| x \\| y | 2 |\n',
    '| a |\n|---|\n| 1 | |\n',
    '```\n| a |\n|---|\n| 1 | 2 |\n```\n',
  ])('accepts a table that loses nothing: %j', (body) => {
    expect(findLoss(body)).not.toBe('cells')
  })
})

describe('literal text', () => {
  const literal = [
    '- 5 degrees', '+ 1', '* star', '# of users', '###### six', '> 5', '1. first', '1) first', '2024. A year',
    '---', '===', '***', '___', '```', '~~~', '[x]: y', '[ ] box', '| a |', '    indented', '  - spaced',
    '[[Design Notes]] from R&D!', 'a &amp; b &lt;', '<div>', 'x <b>y</b>', '<!-- no -->', '*not* _em_ ~~no~~ `no`',
    '[a](b) ![c](d)', 'C:\\Users\\me\\', 'a\\*b', 'a_b_c and __init__', '!', 'Hey!', '5 < 6 > 4 & 7',
    'see http://example.com/a_b*c and www.example.com', 'me@example.com', '$x_1$ + $y_2$', 'wc -l | sort',
    'one\n- two', 'one\n# two', 'one\n> two', 'one\n2. two\n1. three', 'title\n===', 'title\n---',
    'a | b\n---|---', 'one\n    two', 'end\\\nnext', '#', '-', '>', '1.', 'C# and F #',
    'a) option', 'b. next', 'iv. four', '- [ ] box', '* [x] done', '-\\n[ ] below', '--', '--\\nmore', 'text\\n```js', 'text\\n~~~',
  ]

  it.each(literal)('stays literal in a paragraph: %j', (value) => {
    const { markdown, expected, actual } = readsBack([paragraph(text(value))])

    // Spaces that start a continued line are dropped by every markdown reader.
    const trim = json => JSON.parse(JSON.stringify(json).replace(/\\n +/g, '\\n'))
    // Written addresses become links; the text is the same.
    const plain = json => json.content.map(node => [node.type, (node.content ?? []).map(part => part.text).join('')])
    expect(plain(trim(actual)), markdown).toEqual(plain(trim(expected)))
  })

  it.each(literal)('stays literal in a list, quote and heading: %j', (value) => {
    const inner = paragraph(text(value))
    for (const block of [
      { type: 'bulletList', content: [{ type: 'listItem', content: [inner] }] },
      { type: 'orderedList', attrs: { start: 10 }, content: [{ type: 'listItem', content: [inner] }] },
      { type: 'blockquote', content: [inner] },
      { type: 'heading', attrs: { level: 2 }, content: [text(value.replace(/\n/g, ' ').trim())] },
    ]) {
      const { markdown, expected, actual } = readsBack([block])
      const outline = json => JSON.stringify(json, (key, v) => (key === 'marks' || key === 'attrs' ? undefined : v))
        .replace(/\\n +/g, '\\n')
      const merged = json => outline(json).replace(/"\},\{"type":"text","text":"/g, '').replace(/"text":" +/g, '"text":"')
      expect(merged(actual), markdown).toBe(merged(expected))
    }
  })

  it('escapes only the characters that need it', () => {
    expect(readsBack([paragraph(text('[[Design Notes]] from R&D!'))]).markdown).toBe('[[Design Notes]] from R&D!')
    expect(readsBack([paragraph(text('- 5 degrees'))]).markdown).toBe('\\- 5 degrees')
    expect(readsBack([paragraph(text('# of users'))]).markdown).toBe('\\# of users')
    expect(readsBack([paragraph(text('> 5'))]).markdown).toBe('\\> 5')
    expect(readsBack([paragraph(text('1. x'))]).markdown).toBe('1\\. x')
  })

  it('stays apart from the formatting next to it', () => {
    for (const content of [
      [text('look!'), text('here', { type: 'link', attrs: { href: 'a.md' } })],
      [text('a*'), text('bold', { type: 'bold' }), text('*b')],
      [text('x\\'), text('it', { type: 'italic' })],
      [text('it`s '), text('code', { type: 'code' })],
      [text('x*y [z]', { type: 'italic' })],
      [text('a\\[b]', { type: 'link', attrs: { href: 'a.md' } })],
    ]) {
      const { markdown, expected, actual } = readsBack([paragraph(...content)])
      expect(actual, markdown).toEqual(expected)
    }
  })

  it.each(['my file.md', 'a (1).md', 'a).md', 'x<y>.md'])('keeps a link and an image to %j', (href) => {
    const linked = readsBack([paragraph(text('l', { type: 'link', attrs: { href } }))])
    expect(linked.actual.content[0].content[0].marks?.[0].type, linked.markdown).toBe('link')
    expect(decodeURIComponent(linked.actual.content[0].content[0].marks[0].attrs.href)).toBe(href)

    const image = readsBack([paragraph(text('see '), { type: 'image', attrs: { src: href, alt: 'i' } })])
    expect(image.actual.content[0].content[1]?.type, image.markdown).toBe('image')
  })
})

describe('saving after an edit', () => {
  const file = [
    'A paragraph that is',
    'wrapped by hand over',
    'three lines.',
    '',
    '* star item that',
    '  continues',
    '* two',
    '',
    '',
    '|a|b|',
    '|-|-|',
    '|1|~x~|',
    '',
    '> quoted and',
    'lazy',
    '',
    'Title',
    '=====',
    '',
  ].join('\n')

  it('writes an untouched file as it was', () => {
    expect(findLoss(file)).toBeNull()
    expect(open(file).save()).toBe(file)
  })

  it('changes only the typed text of a wrapped paragraph', () => {
    const { editor, save } = open(file)
    type(editor, 'wrapped', ' carefully')

    expect(save()).toBe(file.replace('wrapped', 'wrapped carefully'))
  })

  it('keeps the wraps of a list item indented', () => {
    const { editor, save } = open('1. one that\n   wraps\n2. two\n')
    type(editor, 'wraps', ' here')

    expect(save()).toBe('1. one that\n   wraps here\n2. two\n')
  })

  it('leaves other blocks alone when a block is added or removed', () => {
    const { editor, save } = open(file)
    editor.commands.insertContentAt(editor.state.doc.child(0).nodeSize, paragraph(text('# new')))
    expect(save()).toBe(file.replace('three lines.\n', 'three lines.\n\n\\# new\n'))

    editor.commands.deleteRange({ from: 0, to: editor.state.doc.child(0).nodeSize })
    expect(save()).toBe(file.replace(/^[\s\S]*?lines\.\n\n/, '\\# new\n\n'))
  })

  it('keeps a file without a final newline that way', () => {
    const { editor, save } = open('one\n\ntwo')
    type(editor, 'two', '!')

    expect(save()).toBe('one\n\ntwo!')
  })

  it('writes the same meaning as a full rewrite', () => {
    const { editor, save } = open('- a\n\ntext\n\n- b\n')
    editor.commands.deleteRange({ from: editor.state.doc.child(0).nodeSize, to: after(editor, 'text') + 1 })

    expect(shape(save())).toBe(shape(editor.getMarkdown()))
  })
})

describe('joining and changing blocks', () => {
  it('keeps wraps when two paragraphs are joined', () => {
    const { editor, save } = open('a\nb\n\nc\nd\n')
    editor.commands.setTextSelection(after(editor, 'b'))
    editor.commands.joinForward()

    expect(save()).toBe('a\nbc\nd\n')
  })

  it('keeps wraps when a paragraph is split and joined again', () => {
    const { editor, save } = open('one\ntwo three\n')
    editor.commands.setTextSelection(after(editor, 'two'))
    editor.commands.splitBlock()
    editor.commands.joinBackward()

    expect(save()).toBe('one\ntwo three\n')
  })

  it('keeps wraps when a paragraph becomes a list item and back', () => {
    const { editor, save } = open('one\ntwo\n')
    editor.commands.setTextSelection(1)
    editor.commands.toggleBulletList()
    expect(save()).toBe('- one\n  two\n')
    editor.commands.toggleBulletList()
    expect(save()).toBe('one\ntwo\n')
  })

  it('writes a wrapped paragraph made into a heading on one line', () => {
    const { editor, save } = open('one\ntwo\n')
    editor.commands.setTextSelection(1)
    editor.commands.toggleHeading({ level: 2 })

    expect(save()).toBe('## one two\n')
  })

  it('still makes a real line break when asked', () => {
    const { editor, save } = open('one\ntwo\n')
    editor.commands.setTextSelection({ from: after(editor, 'one'), to: after(editor, 'one') + 1 })
    editor.commands.setHardBreak()

    expect(save()).toBe('one  \ntwo\n')
  })
})

describe('pasting', () => {
  const paste = (editor, value) => editor.view.pasteText(value)

  it.each(['- 5 degrees', '# of users', '> 5', '1. x', 'a) y', '- [ ] box', '**not bold**', '[[a]] & <b>'])('keeps %j literal', (value) => {
    const { editor, save } = open('start\n')
    editor.commands.setTextSelection(editor.state.doc.content.size)
    editor.commands.splitBlock()
    paste(editor, value)

    const again = open(save()).editor.state.doc
    expect(again.child(1).type.name, save()).toBe('paragraph')
    expect(again.child(1).textContent, save()).toBe(value)
  })

  it('keeps line wraps, and starts a paragraph at a blank line', () => {
    const { editor, save } = open('start\n')
    editor.commands.setTextSelection(after(editor, 'start'))
    paste(editor, ' one\r\ntwo\n- three\n\nfour\n')

    expect(save()).toBe('start one\ntwo\n\\- three\n\nfour\n')
  })

  it('keeps the wraps of text copied inside the editor', () => {
    const { editor, save } = open('one\ntwo\n\nend\n')
    const html = '<p data-pm-slice="1 1 []">one\ntwo</p>'
    editor.commands.setTextSelection(after(editor, 'end'))
    editor.view.pasteHTML(html)

    expect(save()).toBe('one\ntwo\n\nendone\ntwo\n')
  })

  it('reads pasted web pages as HTML does', () => {
    const { editor, save } = open('x\n')
    editor.commands.setTextSelection(after(editor, 'x'))
    editor.view.pasteHTML('<p>\n  one\n  two\n</p>')

    expect(save()).toBe('xone two\n')
  })
})

describe('realistic text next to formatting', () => {
  it.each([
    'Run snake_case and a * b, [x] and [[Wiki]] R&D ~5 then ',
    'see http://a.com/x_y_(z) or www.b.org/a*b and me_1@x.org now ',
    'C:\\Users\\me costs $5! ',
    'f(x) = a_1 + b_2 ',
  ])('writes %j without escapes', (value) => {
    const { markdown, expected, actual } = readsBack([paragraph(text(value), text('bold', { type: 'bold' }), text(' and '), text('code', { type: 'code' }))])

    expect(markdown).toBe(`${value}**bold** and \`code\``)
    expect(actual.content[0].content.at(-1)).toEqual(expected.content[0].content.at(-1))
  })
})

describe('typing in the page', () => {
  it('reads a changed paragraph back with its wraps', () => {
    const { editor } = open('one\ntwo\n')
    const parser = editor.view.someProp('domParser')
    const dom = document.createElement('div')
    dom.innerHTML = '<p>one\ntwo more</p>'
    const doc = parser.parse(dom, { preserveWhitespace: true })

    expect(doc.child(0).childCount).toBe(1)
    expect(doc.child(0).textContent).toBe('one\ntwo more')
  })
})

describe('random punctuation', () => {
  const atoms = ['a', 'b', ' ', ' ', '1', '2', '.', ')', '-', '+', '*', '_', '~', '`', '#', '>', '<', '&', ';', '!', '[', ']', '(', '|', '=', ':', '\\', '"', '/', '@', 'x', '\n', 'amp', '[ ] ', '&lt;']
  // A fixed seed: every run checks the same texts.
  let seed = 7
  const random = below => (seed = (seed * 48271) % 2147483647) % below

  it('stays literal in paragraphs, lists, quotes and headings', () => {
    const editor = new Editor({ extensions: createExtensions() })
    const outline = (doc) => {
      const out = []
      doc.descendants((node) => {
        if (node.isTextblock)
          out.push(node.textContent.replace(/[ \t\u00a0]+/g, ' ').replace(/ ?\n[ \n]*/g, '\n').trim())
        if (!node.isText)
          out.push(node.type.name)
      })

      return out
    }
    for (let n = 0; n < 4000; n++) {
      const value = Array.from({ length: 1 + random(12) }, () => atoms[random(atoms.length)]).join('').trim().replace(/\n\s*\n/g, '\n')
      if (!value)
        continue
      const inner = paragraph(text(value))
      const block = [
        inner,
        { type: 'bulletList', content: [{ type: 'listItem', content: [inner] }] },
        { type: 'blockquote', content: [inner] },
        { type: 'heading', attrs: { level: 1 }, content: [text(value.replace(/\n/g, ' '))] },
      ][n % 4]
      const wanted = editor.schema.nodeFromJSON({ type: 'doc', content: [block] })
      const markdown = editor.markdown.serialize(wanted.toJSON())

      expect(outline(editor.schema.nodeFromJSON(editor.markdown.parse(markdown))), markdown).toEqual(outline(wanted))
    }
  }, 60_000)
})
