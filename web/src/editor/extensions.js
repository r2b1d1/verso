import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight'
import Image from '@tiptap/extension-image'
import { TaskItem, TaskList } from '@tiptap/extension-list'
import Link from '@tiptap/extension-link'
import { Table, TableKit } from '@tiptap/extension-table'
import { Markdown } from '@tiptap/markdown'
import StarterKit from '@tiptap/starter-kit'
import { common, createLowlight } from 'lowlight'
import { Marked } from 'marked'
import { IndentedListItem, LiteralHeading, LiteralParagraph, NumberedList } from './blocks'
import { diagramNodeView, linkedDiagramView } from './diagramNodeView'
import { isBareAddress, useMinimalEscaping } from './escaping'
import { diagramFileKind } from './files'
import { LiteralInput } from './input'
import { localPath, resolveImage } from './paths'

const lowlight = createLowlight(common)

// An address with spaces or brackets needs "<…>" to remain a link.
const destination = address => (/[\s<>()]/.test(address ?? '')
  ? `<${address.replace(/[<>\n]/g, encodeURIComponent)}>`
  : address)

const withDestination = (node, name) => ({ ...node, attrs: { ...node.attrs, [name]: destination(node.attrs?.[name]) } })

// Displays relative images without changing the address that gets saved. An
// image inside a link, such as a badge, keeps the link as its own attributes
// because tiptap's markdown parser cannot put a link mark on an image.
const LocalImage = Image.extend({
  addAttributes() {
    return { ...this.parent?.(), href: { default: null }, linkTitle: { default: null } }
  },
  addOptions() {
    return { ...this.parent?.(), docPath: '', previews: false }
  },
  renderMarkdown(node, ...rest) {
    const image = this.parent(withDestination(node, 'src'), ...rest)
    const { href, linkTitle } = withDestination(node, 'href').attrs
    if (!href)
      return image

    return linkTitle ? `[${image}](${href} "${linkTitle}")` : `[${image}](${href})`
  },
  addNodeView() {
    return ({ node }) => {
      const path = localPath(this.options.docPath, node.attrs.src)
      const kind = this.options.previews ? diagramFileKind(path) : null
      if (kind)
        return linkedDiagramView(kind, path, node.attrs.alt || path)

      const img = document.createElement('img')

      img.src = resolveImage(this.options.docPath, node.attrs.src)
      img.alt = node.attrs.alt ?? ''
      const title = node.attrs.title ?? node.attrs.href
      if (title)
        img.title = title

      return { dom: img }
    }
  },
})

const ImageAwareLink = Link.extend({
  renderMarkdown(node, helpers, context) {
    const { href, title } = node.attrs ?? {}
    // An address written out on its own stays that way.
    if (!title && isBareAddress(context?.meta?.markText, href))
      return helpers.renderChildren(node.content)

    return this.parent(withDestination(node, 'href'), helpers, context)
  },
  parseMarkdown(token, helpers) {
    const [image, ...others] = token.tokens ?? []
    if (image?.type !== 'image' || others.length)
      return this.parent(token, helpers)

    return helpers.createNode('image', {
      src: image.href,
      alt: image.text,
      title: image.title,
      href: token.href,
      linkTitle: token.title,
    })
  },
})

// Tiptap pads tables with newlines of its own, leaving double blank lines.
const TightTable = Table.extend({
  renderMarkdown(...args) {
    return this.parent(...args).replace(/^\n+|\n+$/g, '')
  },
})

// A fence must be longer than any fence in the code, or the block ends early.
const FencedCodeBlock = CodeBlockLowlight.extend({
  renderMarkdown(node) {
    const code = (node.content ?? []).map(part => part.text ?? '').join('')
    const inside = [...code.matchAll(/^ {0,3}(`{3,})/gm)].map(match => match[1].length)
    const fence = '`'.repeat(Math.max(2, ...inside) + 1)

    return `${fence}${node.attrs?.language ?? ''}\n${code}\n${fence}`
  },
})

// Code blocks that describe a diagram get a drawing below the code.
const DiagramCodeBlock = FencedCodeBlock.extend({
  addNodeView() {
    return diagramNodeView
  },
})

const PlainMarkdown = Markdown.extend({
  onBeforeCreate(...args) {
    this.parent?.(...args)
    useMinimalEscaping(this.editor.markdown)
  },
})

// The same set is used to edit and to check that a file survives editing.
// Previews are only for the visible editor: the check draws nothing.
export const createExtensions = (docPath = '', { previews = false } = {}) => [
  StarterKit.configure({
    codeBlock: false,
    // Replaced by ImageAwareLink.
    link: false,
    // Replaced by the versions that keep literal text literal.
    paragraph: false,
    heading: false,
    listItem: false,
    orderedList: false,
    // Markdown has no underline.
    underline: false,
    // An added empty paragraph would end up in the file.
    trailingNode: false,
  }),
  LiteralParagraph,
  LiteralHeading,
  IndentedListItem,
  NumberedList,
  LiteralInput,
  // Each editor gets its own parser; the default one is shared and would
  // collect the custom syntax of every editor ever created.
  PlainMarkdown.configure({ marked: new Marked(), markedOptions: { gfm: true } }),
  ImageAwareLink.configure({ openOnClick: false }),
  TableKit.configure({ table: false }),
  TightTable,
  TaskList,
  TaskItem.configure({ nested: true }),
  (previews ? DiagramCodeBlock : FencedCodeBlock).configure({ lowlight }),
  LocalImage.configure({ inline: true, allowBase64: true, docPath, previews }),
]
