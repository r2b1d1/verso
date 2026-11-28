import { Marked } from 'marked'

// Tiptap writes literal text with HTML entities and backslash escapes, which
// rewrites plain words such as "R&D" on save. Text is written as it is, and
// only the characters that would otherwise read as something else are escaped.
const parser = new Marked({ gfm: true })
const entity = /&(#\d+|#x[\da-f]+|[a-z][\da-z]*);/i
const tagStart = /<[a-z!/?]/i
const special = /[\\`*_~[\]()!<&:@.|]/

// A link token that is just the address written out.
const bare = token => token.type === 'link' && token.raw === token.text && !entity.test(token.raw)

// What markdown says: its text, with anything that is not plain text marked.
const meaning = tokens => tokens.map((token) => {
  if (token.type === 'text' && !entity.test(token.raw) && !tagStart.test(token.raw))
    return token.raw
  if (token.type === 'escape')
    return token.text
  if (bare(token))
    return token.raw

  return `\0${token.type}(${token.tokens ? meaning(token.tokens) : token.raw})`
}).join('')

const read = markdown => meaning(parser.Lexer.lexInline(markdown, parser.defaults))

// Whether the markdown reads back as this plain text, also with the given
// markdown written before and after it: no delimiter may pair across them.
function reads(markdown, text, before, after) {
  return read(markdown) === text
    && (!before || read(before + markdown) === read(before) + text)
    && (!after || read(markdown + after) === text + read(after))
}

// Longer texts are escaped throughout: searching them would stall the page.
const maxSearched = 20_000

const insert = (text, positions) => [...text].map((char, i) => (positions.has(i) ? `\\${char}` : char)).join('')

// Delimiters work in pairs, so all of one kind are escaped or none: writing
// "\\*one\\*" is clearer than escaping only its first asterisk.
function unitsOf(chars, positions) {
  const units = new Map()
  for (const i of positions) {
    const char = chars[i]
    const kind = '*_~`'.includes(char) ? char : '[]'.includes(char) ? '[]' : i
    units.set(kind, [...units.get(kind) ?? [], i])
  }

  return [...units.values()]
}

// escapeText returns the shortest escaping found, or null if there is none.
// The positions in required are escaped even when the text reads fine alone;
// before and after are what is written next to it.
export function escapeText(text, { required = [], before = '', after = '' } = {}) {
  if (text.length > maxSearched)
    return null
  const chars = [...text]
  const escaped = new Set(required)
  // A backslash before an escaped character would take the escape for itself.
  for (const position of escaped) {
    if (chars[position - 1] === '\\')
      escaped.add(position - 1)
  }
  const works = positions => reads(insert(text, positions), text, before, after)
  if (works(escaped))
    return insert(text, escaped)

  const optional = chars.map((char, i) => i).filter(i => special.test(chars[i]) && !escaped.has(i))
  const all = new Set([...escaped, ...optional])
  if (!works(all))
    return null

  // Drops escapes in ever smaller groups while the text still reads the same.
  const drop = (units) => {
    const group = units.flat()
    group.forEach(i => all.delete(i))
    if (works(all))
      return
    group.forEach(i => all.add(i))
    if (units.length > 1) {
      const half = Math.ceil(units.length / 2)
      drop(units.slice(0, half))
      drop(units.slice(half))
    }
  }
  if (optional.length)
    drop(unitsOf(chars, optional))

  return insert(text, all)
}

// Characters that can join with whatever is written before or after the text.
function edges(text, previous, next) {
  const chars = [...text]
  const last = chars.length - 1
  const required = []
  if (previous && /[*_~`]/.test(chars[0]))
    required.push(0)
  if (next && /[*_~`\\!<]/.test(chars[last]))
    required.push(last)

  return required
}

const delimiters = { bold: ['**'], italic: ['*'], strike: ['~~'], code: ['`'], link: ['[', '](u)'] }

// Roughly how a neighbouring node is written, before its own escaping.
function written(node) {
  if (node.type !== 'text')
    return node.type === 'image' ? '![i](u)' : ' '

  return (node.marks ?? []).reduce((text, mark) => {
    const [open, close = open] = delimiters[mark.type ?? mark] ?? ['']

    return `${open}${text}${close}`
  }, node.text)
}

// Whether the address, written without link syntax, reads as the same link.
export function isBareAddress(text, href) {
  if (!text)
    return false
  const [token, ...others] = parser.Lexer.lexInline(text, parser.defaults)

  return !others.length && token.type === 'link' && token.raw === text && token.text === text
    && token.href === href && !text.startsWith('<')
}

// useMinimalEscaping changes how one editor writes its text. The method is
// internal to @tiptap/markdown, so the editor tests cover what it produces.
export function useMinimalEscaping(manager) {
  const escapeAll = manager.encodeTextForMarkdown.bind(manager)

  manager.encodeTextForMarkdown = (text, node, parentNode) => {
    const marks = (node.marks ?? []).map(mark => mark.type ?? mark)
    if (marks.includes('code') || parentNode?.type === 'codeBlock')
      return escapeAll(text, node, parentNode)

    const link = (node.marks ?? []).find(mark => mark.type === 'link')
    if (link && !link.attrs?.title && isBareAddress(text, link.attrs?.href))
      return text

    // Spaces before a line wrap would turn it into a line break.
    const plain = text.replace(/[ \t]+\n/g, '\n')
    const siblings = parentNode?.content ?? []
    const at = siblings.indexOf(node)
    const required = edges(plain, siblings[at - 1], at >= 0 && siblings[at + 1])
    // Characters that would end the formatting around this text.
    const closing = marks.flatMap(mark => [...(delimiters[mark] ?? []).join('')].filter(char => '*_~[]'.includes(char)))
    // A stray backtick keeps a link from being read as one.
    if (link)
      closing.push('`')
    for (const [i, char] of [...plain].entries()) {
      if (closing.includes(char))
        required.push(i)
    }

    // Only near neighbours: a paragraph may hold thousands of pieces.
    const around = (from, to) => siblings.slice(from, to).map(written).join('')
    const context = at < 0
      ? { required }
      : { required, before: around(Math.max(0, at - 6), at).slice(-500), after: around(at + 1, at + 7).slice(0, 500) }

    return escapeText(plain, context) ?? escapeText(plain, { required }) ?? escapeAll(plain, node, parentNode)
  }
}
