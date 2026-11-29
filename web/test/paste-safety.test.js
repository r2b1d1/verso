// Nothing pasted may leave live HTML in the file.
import { Editor } from '@tiptap/core'
import { Marked } from 'marked'
import { describe, expect, it } from 'vitest'
import { createExtensions } from '@/editor/extensions'
import { literalOptions } from '@/editor/input'

// jsdom has no clipboard events; ProseMirror only needs one to exist.
globalThis.ClipboardEvent ??= class extends Event {}

const reader = new Marked({ gfm: true })

function paste(html, into = '') {
  const editor = new Editor({ ...literalOptions, extensions: createExtensions(), content: into, contentType: 'markdown' })
  editor.view.pasteHTML(html)

  return { editor, markdown: editor.getMarkdown() }
}

// Whatever a markdown reader would pass on as HTML.
function rawHtml(markdown) {
  const found = []
  reader.walkTokens(reader.lexer(markdown), (token) => {
    // A table cell keeps its line breaks as "<br>".
    if (token.type === 'html' && !/^<br>$/.test(token.raw))
      found.push(token.raw)
  })

  return found
}

const attribute = value => value.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/\n/g, '&#10;').replace(/\r/g, '&#13;')
const nodes = (editor) => {
  const out = []
  editor.state.doc.descendants((node) => {
    for (const mark of node.marks)
      out.push(mark.type.name)
    if (node.type.name === 'image')
      out.push('image')
  })

  return out
}
const reread = markdown => new Editor({ extensions: createExtensions(), content: markdown, contentType: 'markdown' })

describe('pasted HTML', () => {
  it.each([
    `<a href="a.md" title='"><script>alert(2)</script>'>l</a>`,
    `<a href="a.md" title="x\\&quot;><script>1</script>">l</a>`,
    `<a href="a.md" title="a&#10;&#10;<script>1</script>">l</a>`,
    `<img src="a.png" alt='](x) <img src=x onerror=alert(1)>'>`,
    `<img src="a.png" title='"><img src=x onerror=alert(1)>' alt="a&#10;&#10;<script>1</script>">`,
    `<img src="a.png" alt="\\" title="\\">`,
    `<img src="a \\" alt="<b>">`,
    `<img src="a\\" alt="\`](x) <b>">`,
    `<a href="x\\"><img src="a.png"></a>`,
    `<a href="x" title='") <script>1</script>'><img src="a.png"></a>`,
  ])('stays inside its link or picture: %s', (html) => {
    const { editor, markdown } = paste(`<p>${html}</p>`)

    expect(rawHtml(markdown), markdown).toEqual([])
    // A link around a pasted picture is not written; that is not a matter of safety.
    const written = list => (list.includes('image') ? list.filter(name => name !== 'link') : list)
    expect(written(nodes(reread(markdown))), markdown).toEqual(written(nodes(editor)))
  })

  it('keeps titles and descriptions as they were', () => {
    const { markdown } = paste(`<p><a href="a.md" title='say "x" <y> C:\\dir'>l</a> <img src="i.png" alt="a [b] <c>"></p>`)
    const again = reread(markdown).getJSON().content[0].content

    expect(again[0].marks[0].attrs.title).toBe('say "x" <y> C:\\dir')
    expect(again.at(-1).attrs.alt.replace(/\\(?=[<>])/g, '')).toBe('a [b] <c>')
  })

  it('writes one word as a code language, and digits as list numbers', () => {
    expect(paste('<pre><code class="language-a```<script>">x</code></pre>').markdown).toBe('```a\nx\n```')
    expect(paste('<ol type="a" start="3"><li>x</li></ol>').markdown).toBe('3. x')
    expect(paste('<ol start="<b>"><li>x</li></ol>').markdown).toBe('1. x')
  })

  it('leaves no live HTML, whatever the attributes hold', () => {
    const atoms = ['a', ' ', '"', "'", '\\', '<', '>', '[', ']', '(', ')', '`', '!', '*', '_', '|', '&', ';', '#', '\n', '<script>', '</script>', '<img src=x onerror=1>', '-->', '<!--', '](x)', '")', '```', ' - ', '&lt;']
    // A fixed seed: every run checks the same values.
    let seed = 11
    const random = below => (seed = (seed * 48271) % 2147483647) % below
    const value = () => attribute(Array.from({ length: 1 + random(8) }, () => atoms[random(atoms.length)]).join(''))

    for (let n = 0; n < 1500; n++) {
      const link = inner => `<a href="${random(2) ? 'a.md' : value()}" title="${value()}">${inner}</a>`
      const image = `<img src="${random(2) ? 'i.png' : value()}" alt="${value()}" title="${value()}">`
      const inner = [link('text'), image, link(image), `${value()}${link(value())}${image}${value()}`][n % 4]
      const html = [
        `<p>${inner}</p>`,
        `<ul><li><p>${inner}</p></li></ul>`,
        `<h2>${inner}</h2>`,
        `<table><tr><th>${inner}</th></tr><tr><td>${value()}</td></tr></table>`,
        `<blockquote><p>${inner}</p></blockquote><pre><code class="language-${value()}">${value()}</code></pre>`,
      ][random(5)]
      const { markdown } = paste(html)

      expect(rawHtml(markdown), `${html}\n${markdown}`).toEqual([])
    }
  }, 120_000)
})
