// Undoing one change: the blocks of the changes view grouped into changes, and
// the text of the file with one of them back as it was.
import { diffSequences, markdownBlockSpans } from '@/editor/diff'
import { splitDocument } from '@/editor/markdown'

// changesOf compares the bodies of two texts block by block. Each op of a change
// carries its number; undo(number) returns the whole text of after with that
// change back as it was in before, or null when the place cannot be told.
export function changesOf(before, after) {
  const { body: oldBody } = splitDocument(before)
  const { front, body: newBody } = splitDocument(after)
  const oldSpans = markdownBlockSpans(oldBody)
  const newSpans = markdownBlockSpans(newBody)
  const ops = diffSequences(oldSpans.map(s => s.text), newSpans.map(s => s.text), { pairs: true })

  // For each run of changes: the unchanged blocks around it, by their numbers on each side.
  const changes = []
  let i = 0
  let j = 0
  let last = null
  let open = null
  const marked = ops.map((op) => {
    if (op.type === 'same') {
      if (open) {
        open.next = [i, j]
        open = null
      }
      last = [i++, j++]

      return op
    }
    if (!open) {
      open = { prev: last, next: null }
      changes.push(open)
    }
    op.type === 'del' ? i++ : j++

    return { ...op, change: changes.length - 1 }
  })

  function undo(number) {
    const change = changes[number]
    if (!change)
      return null
    // What lies between the unchanged blocks, the space around the change included.
    const gap = (body, spans, side) => {
      const from = change.prev ? spans[change.prev[side]].end : 0
      const to = change.next ? spans[change.next[side]].start : body.length

      return from === null || to === null ? null : [from, to]
    }
    const was = gap(oldBody, oldSpans, 0)
    const now = gap(newBody, newSpans, 1)

    return was && now ? front + newBody.slice(0, now[0]) + oldBody.slice(...was) + newBody.slice(now[1]) : null
  }

  return { ops: marked, undo }
}
