// How blocks are written so that literal text stays literal.
import Heading from '@tiptap/extension-heading'
import { ListItem, OrderedList } from '@tiptap/extension-list'
import Paragraph from '@tiptap/extension-paragraph'
import { Marked } from 'marked'

const parser = new Marked({ gfm: true })

function isParagraph(markdown) {
  const tokens = parser.lexer(markdown).filter(token => token.type !== 'space')

  return tokens.length === 1 && tokens[0].type === 'paragraph'
}

function escapeStart(line) {
  // "1." and "1)" start a numbered list.
  if (/^\s*\d{1,9}[.)]/.test(line))
    return line.replace(/[.)]/, '\\$&')
  // Deep indentation starts a code block, and cannot be escaped with "\".
  if (/^(?: {4}| {0,3}\t)/.test(line))
    return line.replace(/^[ \t]/, space => (space === ' ' ? '&#32;' : '&#9;'))

  return line.replace(/^(\s*)([!-/:-@[-`{-~])/, '$1\\$2')
}

// escapeBlockStarts escapes the first character of any line that would start a
// list, heading, quote, table or other block instead of continuing the text.
export function escapeBlockStarts(markdown) {
  // A blank line would end the paragraph.
  const lines = markdown.replace(/\n(?:[ \t]*\n)+/g, '\n').split('\n')
  for (let i = 0; i < lines.length; i++) {
    const soFar = () => lines.slice(0, i + 1).join('\n')
    if (lines[i].trim() && !isParagraph(soFar()))
      lines[i] = escapeStart(lines[i])
  }

  return lines.join('\n')
}

// Markdown numbers lists with digits only. Tiptap's own reader also takes "a)"
// or "iv." for a list, and turns pasted "1. text" into one.
export const NumberedList = OrderedList.extend({
  // A pasted list numbered with letters is written, and so shown, with digits; a
  // start that is no number counts as 1.
  addAttributes() {
    const attributes = this.parent()

    return {
      type: { ...attributes.type, parseHTML: () => null },
      start: {
        ...attributes.start,
        parseHTML: element => Math.min(Math.max(Number.parseInt(element.getAttribute('start') ?? '1', 10) || 1, 0), 999_999_999),
      },
    }
  },
  markdownTokenizer: {
    ...OrderedList.config.markdownTokenizer,
    tokenize(source, ...rest) {
      return /^\s*[a-z]+[.)]/i.test(source) ? undefined : OrderedList.config.markdownTokenizer.tokenize(source, ...rest)
    },
  },
  addProseMirrorPlugins: () => [],
})

// Lines that would be read as something else although they continue the text:
// a code fence, and "[ ]", which can make a checkbox of the line before.
const escapeLeftovers = markdown => markdown
  .replace(/\n( {0,3})(?=```|~~~)/g, '\n$1\\')
  .replace(/(^|\n)([ \t]*(?:\\?[-+*][ \t]+)?)\[(?=[ xX]\][ \t])/g, (match, start, marker) =>
    (start || marker ? `${start}${marker}\\[` : match))

export const LiteralParagraph = Paragraph.extend({
  renderMarkdown(node, helpers, context) {
    const text = this.parent(node, helpers, context)
    const parent = context?.parentType
    // A table cell holds no blocks.
    if (!node.content?.length || parent === 'tableCell' || parent === 'tableHeader')
      return text

    const safe = escapeBlockStarts(text)
    if (parent !== 'listItem' && parent !== 'taskItem')
      return escapeLeftovers(safe)

    // Under a list item any list marker starts a nested list, and a first line
    // of only dashes or stars turns the item into a divider.
    const nested = safe
      .replace(/\n[ \t]*(?:\d{1,9}[.)]|[-+*])(?=\s|$)/g, line => line.replace(/[-+*.)]$/, '\\$&'))
      .replace(/^(?=[-*_][-*_ \t]*(?:\n|$))/, '\\')

    // At the start of a list item "[ ]" would become a checkbox.
    const first = parent === 'listItem' && context.index === 0

    return escapeLeftovers(first ? nested.replace(/^\[(?=[ xX]\]\s)/, '\\[') : nested)
  },
})

export const LiteralHeading = Heading.extend({
  renderMarkdown(...args) {
    return this.parent(...args)
      // A heading is one line.
      .replace(/[ \t]*\n[ \t]*/g, ' ')
      // Closing "#" characters are not part of a heading.
      .replace(/([ \t])(#+)[ \t]*$/, '$1\\$2')
  },
})

// Wrapped lines of a list item stay indented under its text.
export const IndentedListItem = ListItem.extend({
  renderMarkdown(node, helpers, context) {
    const first = node.content?.[0]
    const ordered = context?.parentType === 'orderedList'
    const number = (context?.meta?.parentAttrs?.start || 1) + (context?.index || 0)
    const indent = ' '.repeat(ordered ? `${number}. `.length : 2)

    return this.parent(node, {
      ...helpers,
      renderChildren(nodes, separator) {
        const text = helpers.renderChildren(nodes, separator)

        return nodes?.length === 1 && nodes[0] === first ? text.replace(/\n[ \t]*(?=\S)/g, `\n${indent}`) : text
      },
    }, context)
  },
})
