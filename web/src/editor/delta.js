// Showing what changed between two texts of a file: the rendered blocks of a
// markdown document with the changes marked, or counts of lines.
import { diffBlocks, diffLines, splitLines } from '@/editor/diff'
import { splitDocument } from '@/editor/markdown'
import { renderMarkdown } from '@/editor/render'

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

const bodyOf = text => splitDocument(text ?? '').body

// Fills element with the blocks of the document as it is now, those that were added or removed marked.
export function renderDelta(element, before, after, path) {
  const ops = diffBlocks(bodyOf(before), bodyOf(after))
  const label = { add: 'Added', del: 'Removed' }
  const holders = ops.map((op) => {
    const holder = document.createElement('div')
    holder.className = `diff-block diff-${op.type}`
    if (label[op.type])
      holder.title = label[op.type]
    holder.append(renderMarkdown(op.value, path))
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
  element.replaceChildren(...holders)
}
