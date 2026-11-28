// Saving writes back the original text of every block that was not edited, so
// an edit changes only the part of the file it was made in.
import { Marked } from 'marked'
import { shape } from './guard'

const parser = new Marked({ gfm: true })
const key = node => JSON.stringify(node.toJSON())
const isEmptyParagraph = node => node?.type.name === 'paragraph' && !node.content.size

// sourceBlocks pairs the top-level blocks of doc with their text in source.
export function sourceBlocks(editor, source, doc) {
  const tokens = parser.lexer(source)
  const blocks = { before: '', after: source.match(/\n*$/)[0], found: new Map() }
  if (tokens.map(token => token.raw).join('') !== source)
    return blocks

  let at = 0 // the next block of doc
  let last = null
  let order = 0
  for (const token of tokens) {
    if (token.type === 'space') {
      if (last)
        last.gap += token.raw
      else
        blocks.before += token.raw
      continue
    }
    const text = token.raw.replace(/\n+$/, '')

    last = { text, gap: token.raw.slice(text.length), order: order++ }

    const parsed = editor.markdown.parse(text).content ?? []
    if (parsed.length !== 1)
      continue
    const wanted = key(editor.schema.nodeFromJSON(parsed[0]))

    // Extra blank lines are empty paragraphs with no text of their own.
    while (at < doc.childCount - 1 && isEmptyParagraph(doc.child(at)) && key(doc.child(at)) !== wanted)
      at++
    if (at < doc.childCount && key(doc.child(at)) === wanted) {
      if (!blocks.found.has(wanted))
        blocks.found.set(wanted, [])
      blocks.found.get(wanted).push(last)
      at++
    }
  }

  return blocks
}

// writeDocument returns doc as markdown, keeping the text of unchanged blocks.
export function writeDocument(editor, doc, blocks) {
  const full = editor.markdown.serialize(doc.toJSON())
  const used = new Map()
  const pieces = []

  doc.forEach((node, offset, index) => {
    const wanted = key(node)
    const count = used.get(wanted) ?? 0
    const original = blocks.found.get(wanted)?.[count]
    if (original) {
      used.set(wanted, count + 1)
      pieces.push(original)

      return
    }
    const repeated = isEmptyParagraph(node) && isEmptyParagraph(doc.maybeChild(index - 1))
    const text = repeated
      ? '&nbsp;'
      : editor.markdown.serialize({ type: 'doc', content: [node.toJSON()] }).replace(/^\n+|\n+$/g, '')
    if (text)
      pieces.push({ text })
  })

  let markdown = pieces.length ? blocks.before : ''
  pieces.forEach((piece, i) => {
    const previous = pieces[i - 1]
    // Blocks that were neighbours keep what was between them.
    const neighbours = previous?.order >= 0 && piece.order === previous.order + 1
    if (i)
      markdown += neighbours ? previous.gap : '\n\n'
    markdown += piece.text
  })
  markdown += blocks.after

  // If joining the pieces changed the meaning, write the whole document anew.
  return shape(markdown) === shape(full) ? markdown : full
}
