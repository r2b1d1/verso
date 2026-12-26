// Showing what changed between two texts of a file: the rendered blocks of a
// markdown document with the changes marked, or counts of lines.
import { diffLines, diffSequences, splitLines, splitWords } from '@/editor/diff'
import { renderMarkdown } from '@/editor/render'
import { changesOf } from '@/editor/undo'

// Beyond this many lines the changes are not marked.
export const markedLines = 20000

export const tooLong = (before, after) => splitLines(before).length + splitLines(after).length > markedLines

// The lines of the file, each with the mark of what happened to it; null for a file too long to compare.
export function markedLinesOf(before, after) {
  return tooLong(before, after) ? null : diffLines(before, after)
}

// How many lines were added and removed; null for a file too long to compare.
export function countChanges(before, after) {
  const ops = markedLinesOf(before, after)
  if (!ops)
    return null

  return {
    added: ops.filter(op => op.type === 'add').length,
    removed: ops.filter(op => op.type === 'del').length,
  }
}

// Two blocks sharing less than this part of their words are different blocks, not
// one that was edited: marking words would mark nearly all of them.
const alike = 0.4

function textNodes(element) {
  const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode())
    nodes.push(walker.currentNode)

  return nodes
}

const isWord = value => !/^\s+$/.test(value)

// Wraps the words of element whose numbers are in changed.
function markWords(element, changed) {
  let n = 0
  for (const node of textNodes(element)) {
    const parts = splitWords(node.data)
    const marked = parts.map((_, i) => changed.has(n + i))
    n += parts.length
    if (!marked.includes(true))
      continue

    const pieces = []
    for (let i = 0; i < parts.length;) {
      let end = i + 1
      // Spaces between two changed words are marked with them.
      while (end < parts.length && (marked[end] || (marked[i] && !isWord(parts[end]) && marked[end + 1])))
        end++
      if (!marked[i]) {
        end = i + 1
        pieces.push(document.createTextNode(parts[i]))
      }
      else {
        const span = document.createElement('span')

        span.className = 'diff-word'
        span.textContent = parts.slice(i, end).join('')
        pieces.push(span)
      }
      i = end
    }
    node.replaceWith(...pieces)
  }
}

// Marks in a removed block and the one that replaced it the words that differ.
export function markChangedWords(before, after) {
  const wordsOf = element => textNodes(element).flatMap(node => splitWords(node.data))
  const ops = diffSequences(wordsOf(before), wordsOf(after))

  const changed = { del: new Set(), add: new Set() }
  let i = 0
  let j = 0
  let kept = 0
  let total = 0
  for (const op of ops) {
    const word = isWord(op.value)
    if (op.type === 'same') {
      i++
      j++
      kept += word ? 2 : 0
      total += word ? 2 : 0
      continue
    }
    if (word) {
      changed[op.type].add(op.type === 'del' ? i : j)
      total++
    }
    op.type === 'del' ? i++ : j++
  }
  if (!total || kept / total < alike)
    return

  markWords(before, changed.del)
  markWords(after, changed.add)
}

// The button that undoes one change, below its last block.
function undoButton(onUndo) {
  const button = document.createElement('button')

  button.type = 'button'
  button.className = 'undo-change'
  button.textContent = 'Undo this change'
  button.addEventListener('click', onUndo)

  return button
}

// Fills element with the blocks of the document as it is now, those that were added or removed marked.
// With onUndo, each change has a button that hands it the text with that change undone.
export function renderDelta(element, before, after, path, onUndo = null) {
  const { ops, undo } = changesOf(before ?? '', after ?? '')
  const label = { add: 'Added', del: 'Removed' }
  const bodies = []
  const holders = ops.map((op) => {
    const holder = document.createElement('div')
    holder.className = `diff-block diff-${op.type}`
    if (label[op.type])
      holder.title = label[op.type]
    const body = renderMarkdown(op.value, path)
    // A fragment empties into the holder, so what was rendered is kept apart.
    const content = document.createElement('div')
    content.append(body)
    holder.append(content)
    bodies.push(content)
    if (label[op.type]) {
      // Said aloud before the block; the styles add a + or - beside it, so colour is not the only sign.
      const note = document.createElement('span')

      note.className = 'visually-hidden'
      note.textContent = `${label[op.type]}: `
      holder.prepend(note)
    }
    // Diagrams are not drawn here; their source is shown as code.
    for (const drawing of holder.querySelectorAll('.diagram')) {
      const code = drawing.querySelector('pre')
      if (code)
        drawing.replaceWith(code)
      else
        drawing.remove()
    }

    return holder
  })
  ops.forEach((op, i) => {
    if (op.type === 'del' && ops[i + 1]?.type === 'add')
      markChangedWords(bodies[i], bodies[i + 1])
  })
  element.replaceChildren(...holders)
  if (!onUndo)
    return
  ops.forEach((op, i) => {
    const text = op.type !== 'same' && ops[i + 1]?.change !== op.change ? undo(op.change) : null
    if (text !== null)
      holders[i].after(undoButton(() => onUndo(text)))
  })
}
