// How typed and pasted text enters the editor.
import { Extension } from '@tiptap/core'
import { DOMParser, Fragment, Slice } from '@tiptap/pm/model'
import { Plugin } from '@tiptap/pm/state'
import { ReplaceStep } from '@tiptap/pm/transform'

// A line wrap inside a paragraph is part of its text. ProseMirror turns it into
// a line break when it reads back what the browser changed, unless it is told to
// keep all whitespace.
const keepWraps = options => (options.preserveWhitespace ? { ...options, preserveWhitespace: 'full' } : options)

// Plain text is pasted literally: a blank line starts a new paragraph and other
// line wraps stay inside it.
export function pastedText(text, $context) {
  const { schema } = $context.doc.type
  const paragraphs = text
    .replace(/\r\n?/g, '\n')
    .replace(/^\n+|\n+$/g, '')
    .split(/\n(?:[ \t]*\n)+/)
    .map(part => schema.nodes.paragraph.create(null, part ? schema.text(part, $context.marks()) : null))

  // Open at both ends, so the text joins the paragraph it is pasted into.
  return new Slice(Fragment.from(paragraphs), 1, 1)
}

// Editor options: pasted text stays as it is, not read as formatting.
export const literalOptions = { enablePasteRules: false }

// When ProseMirror joins or retypes blocks it also turns their line wraps into
// line breaks. This turns them back.
function restoreWraps(transactions, oldState, state) {
  const wraps = []
  for (const transaction of transactions) {
    wraps.forEach((wrap, i) => { wraps[i] = transaction.mapping.map(wrap) })
    // A line break typed over a wrap is a single step, and is meant.
    if (transaction.steps.length < 2)
      continue
    transaction.steps.forEach((step, i) => {
      const replaced = step instanceof ReplaceStep && step.to - step.from === 1 && step.slice.content
      if (replaced && replaced.childCount === 1 && replaced.firstChild.type.name === 'hardBreak'
        && transaction.docs[i].textBetween(step.from, step.to) === '\n')
        wraps.push(transaction.mapping.slice(i + 1).map(step.from))
    })
  }
  const restored = state.tr
  for (const at of wraps) {
    const node = state.doc.nodeAt(at)
    if (node?.type.name === 'hardBreak')
      restored.replaceWith(at, at + 1, state.schema.text('\n', node.marks))
  }

  return restored.docChanged ? restored : null
}

export const LiteralInput = Extension.create({
  name: 'literalInput',

  addProseMirrorPlugins() {
    const parser = DOMParser.fromSchema(this.editor.schema)

    return [new Plugin({
      appendTransaction: restoreWraps,
      props: {
        // Reads what was typed.
        domParser: Object.assign(Object.create(parser), {
          parse: (dom, options = {}) => parser.parse(dom, keepWraps(options)),
        }),
        // Reads pasted HTML; only the editor's own keeps its whitespace.
        clipboardParser: Object.assign(Object.create(parser), {
          parseSlice: (dom, options = {}) => parser.parseSlice(dom, keepWraps(options)),
        }),
        clipboardTextParser: pastedText,
      },
    })]
  },
})
