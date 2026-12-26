// What changed between two versions of a file: a diff of lines for the source
// and a diff of blocks (paragraphs, lists, tables, code...) for the rendered view.
import { Marked } from 'marked'

const lexer = new Marked({ gfm: true })

// Above this many table cells the exact diff is not attempted: the changed
// middle is shown as removed and added as a whole.
const maxCells = 4_000_000

const same = value => ({ type: 'same', value })
const add = value => ({ type: 'add', value })
const del = value => ({ type: 'del', value })

function middle(a, b) {
  if (!a.length)
    return b.map(add)
  if (!b.length)
    return a.map(del)
  if ((a.length + 1) * (b.length + 1) > maxCells)
    return [...a.map(del), ...b.map(add)]

  // The length of the longest common run of a[i..] and b[j..] is at t[i * w + j].
  const w = b.length + 1
  const t = new Uint32Array((a.length + 1) * w)
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--)
      t[i * w + j] = a[i] === b[j] ? t[(i + 1) * w + j + 1] + 1 : Math.max(t[(i + 1) * w + j], t[i * w + j + 1])
  }

  const ops = []
  let i = 0
  let j = 0
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      ops.push(same(a[i++]))
      j++
    }
    else if (t[(i + 1) * w + j] >= t[i * w + j + 1]) {
      ops.push(del(a[i++]))
    }
    else {
      ops.push(add(b[j++]))
    }
  }
  while (i < a.length)
    ops.push(del(a[i++]))
  while (j < b.length)
    ops.push(add(b[j++]))

  return ops
}

// Within a run of changes, what was removed comes before what was added; with
// pairs, each removed item is followed by the one that most likely replaced it.
function grouped(ops, pairs) {
  const out = []
  let removed = []
  let added = []
  const flush = () => {
    if (pairs) {
      for (let i = 0; i < Math.max(removed.length, added.length); i++)
        out.push(...[removed[i], added[i]].filter(Boolean))
    }
    else {
      out.push(...removed, ...added)
    }
    removed = []
    added = []
  }
  for (const op of ops) {
    if (op.type === 'same') {
      flush()
      out.push(op)
    }
    else {
      (op.type === 'del' ? removed : added).push(op)
    }
  }
  flush()

  return out
}

// diffSequences compares two arrays of strings: [{ type: 'same' | 'add' | 'del', value }].
export function diffSequences(a, b, { pairs = false } = {}) {
  let start = 0
  while (start < a.length && start < b.length && a[start] === b[start])
    start++

  let endA = a.length
  let endB = b.length
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--
    endB--
  }

  return grouped([
    ...a.slice(0, start).map(same),
    ...middle(a.slice(start, endA), b.slice(start, endB)),
    ...a.slice(endA).map(same),
  ], pairs)
}

export const splitLines = text => text === '' ? [] : text.replace(/\n$/, '').split('\n')

// The items of a list, each as written. An ordered item gets the number it shows
// in the whole list, so that alone it shows the same.
function listItems(list) {
  return list.items.map((item, i) => list.ordered
    ? item.raw.replace(/^(\s*)\d+/, `$1${list.start + i}`)
    : item.raw)
}

// markdownBlocks cuts markdown into its top-level blocks, as written; a list is
// cut into its items, so that one changed item does not mark them all.
export function markdownBlocks(text) {
  return lexer.lexer(text)
    .filter(token => token.type !== 'space')
    .flatMap(token => token.type === 'list' ? listItems(token) : [token.raw])
    .map(raw => raw.trim())
    .filter(Boolean)
}

// markdownBlockSpans is markdownBlocks with where each block stands in text:
// { text, start, end }, start and end null when the place cannot be told.
export function markdownBlockSpans(text) {
  let from = 0
  const locate = (raw, shown) => {
    const written = raw.trim()
    const start = text.indexOf(written, from)
    if (start < 0)
      return { text: shown.trim(), start: null, end: null }
    from = start + written.length

    return { text: shown.trim(), start, end: from }
  }

  return lexer.lexer(text)
    .filter(token => token.type !== 'space')
    .flatMap(token => token.type === 'list'
      ? listItems(token).map((shown, i) => locate(token.items[i].raw, shown))
      : [locate(token.raw, token.raw)])
    .filter(span => span.text)
}

// Words and the spaces between them.
export const splitWords = text => text.match(/\s+|[\p{L}\p{N}_]+|[^\s\p{L}\p{N}_]/gu) ?? []

export const diffLines = (before, after) => diffSequences(splitLines(before), splitLines(after))
// Blocks that changed are shown in pairs, so a rewritten paragraph is read next to its old text.
export const diffBlocks = (before, after) => diffSequences(markdownBlocks(before), markdownBlocks(after), { pairs: true })
