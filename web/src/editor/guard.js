// Decides whether a markdown body survives a trip through the rich editor. It
// compares what is written, not how it looks: only differences of style that
// are listed in shape() are accepted.
import { Editor } from '@tiptap/core'
import { Marked } from 'marked'
import { createExtensions } from './extensions'

const maxChecked = 500_000

// A private instance: the editor teaches its own parser extra syntax.
const marked = new Marked({ gfm: true })

export function roundTrip(body) {
  const editor = new Editor({ extensions: createExtensions(), content: body, contentType: 'markdown' })
  try {
    return editor.getMarkdown()
  }
  finally {
    editor.destroy()
  }
}

// Inline content, with what was typed. Ignored: which character marks emphasis,
// how many backticks surround code, and spaces around a line break.
function inline(tokens = []) {
  const out = []
  let text = ''
  const flush = () => {
    if (text)
      out.push(text.replace(/[ \t]*\n[ \t]*/g, '\n'))
    text = ''
  }

  for (const token of tokens) {
    if (token.type === 'text' && !token.tokens) {
      text += token.raw
      continue
    }
    flush()
    switch (token.type) {
      case 'text': out.push(...inline(token.tokens)); break
      case 'strong':
      case 'em':
      case 'del': out.push([token.type, inline(token.tokens)]); break
      case 'codespan': out.push(['code', token.text]); break
      case 'br': out.push(['break']); break
      case 'image': out.push(['image', token.href, token.title ?? '', token.text]); break
      case 'link': {
        // [text](url), <url> and a bare url are written differently.
        const form = token.raw.startsWith('[') ? 'bracket' : token.raw.startsWith('<') ? 'angle' : 'bare'
        out.push(['link', form, token.href, token.title ?? '', inline(token.tokens)])
        break
      }
      // Escapes, HTML and anything unknown must be written the same.
      default: out.push([token.type, token.raw])
    }
  }
  flush()

  return out
}

// Blocks. Ignored: list markers, heading and code fence styles, table padding,
// divider characters, and blank lines (so also tight against loose lists).
function blocks(tokens) {
  return tokens.flatMap((token) => {
    switch (token.type) {
      case 'space':
      case 'checkbox': return []
      case 'paragraph': return [['text', inline(token.tokens)]]
      case 'text': return [['text', inline(token.tokens ?? [token])]]
      case 'heading': return [['heading', token.depth, inline(token.tokens)]]
      case 'code': return [['code', token.lang ?? '', token.text.replace(/\n+$/, '')]]
      case 'blockquote': return [['quote', blocks(token.tokens)]]
      case 'list': return [['list', token.ordered, token.start, token.items.map(item =>
        [Boolean(item.task), Boolean(item.checked), blocks(item.tokens)])]]
      case 'table': return [['table', token.align, [token.header, ...token.rows].map(row => row.map(cell => inline(cell.tokens)))]]
      case 'hr': return [['divider']]
      case 'html': return [['html', token.raw.trim()]]
      default: return [[token.type, token.raw.trim()]]
    }
  })
}

// What a markdown text says, without its style.
export const shape = body => JSON.stringify(blocks(marked.lexer(body)))

const withoutCode = body => body
  .replace(/^ {0,3}(`{3,}|~{3,})[\s\S]*?^ {0,3}\1/gm, '')
  .replace(/`[^`\n]*`/g, '')

// A row with more cells than the header, often because of a "|" that was not
// escaped. Markdown readers, the editor among them, drop the extra text.
function hasExtraCells(body) {
  let found = false
  marked.walkTokens(marked.lexer(body), (token) => {
    if (token.type !== 'table')
      return
    for (const row of token.raw.replace(/\n+$/, '').split('\n').slice(2)) {
      const cells = row.trim().replace(/\\./g, '__').replace(/^\||\|$/g, '').split('|')
      found ||= cells.slice(token.header.length).some(cell => cell.trim())
    }
  })

  return found
}

// Losses that rich editing may not be forced past.
export const isFinal = loss => loss === 'cells'

// findLoss returns null when rich editing is safe, otherwise a reason key.
export function findLoss(body) {
  try {
    // Checked first, whatever the size: this one cannot be overridden.
    if (hasExtraCells(body))
      return 'cells'
    if (body.length > maxChecked)
      return 'large'
    if (/\[\^[^\]\s]+\]/.test(withoutCode(body)))
      return 'footnotes'
    // The editor has no place for link definitions, used or not.
    if (Object.keys(marked.lexer(body).links).length)
      return 'definitions'

    return shape(body) === shape(roundTrip(body)) ? null : 'changed'
  }
  catch (error) {
    console.warn('mdtap: rich editor check failed', error)

    return 'error'
  }
}
