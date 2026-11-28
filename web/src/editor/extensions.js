import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight'
import Image from '@tiptap/extension-image'
import { TaskItem, TaskList } from '@tiptap/extension-list'
import Link from '@tiptap/extension-link'
import { Table, TableKit } from '@tiptap/extension-table'
import { Markdown } from '@tiptap/markdown'
import StarterKit from '@tiptap/starter-kit'
import { common, createLowlight } from 'lowlight'
import { Marked } from 'marked'
import { diagramNodeView, linkedDiagramView } from './diagramNodeView'
import { diagramFileKind } from './files'
import { localPath, resolveImage } from './paths'

const lowlight = createLowlight(common)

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
    const image = this.parent(node, ...rest)
    const { href, linkTitle } = node.attrs ?? {}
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

// Code blocks that describe a diagram get a drawing below the code.
const DiagramCodeBlock = CodeBlockLowlight.extend({
  addNodeView() {
    return diagramNodeView
  },
})

// The same set is used to edit and to check that a file survives editing.
// Previews are only for the visible editor: the check draws nothing.
export const createExtensions = (docPath = '', { previews = false } = {}) => [
  StarterKit.configure({
    codeBlock: false,
    // Replaced by ImageAwareLink.
    link: false,
    // Markdown has no underline.
    underline: false,
    // An added empty paragraph would end up in the file.
    trailingNode: false,
  }),
  // Each editor gets its own parser; the default one is shared and would
  // collect the custom syntax of every editor ever created.
  Markdown.configure({ marked: new Marked(), markedOptions: { gfm: true } }),
  ImageAwareLink.configure({ openOnClick: false }),
  TableKit.configure({ table: false }),
  TightTable,
  TaskList,
  TaskItem.configure({ nested: true }),
  (previews ? DiagramCodeBlock : CodeBlockLowlight).configure({ lowlight }),
  LocalImage.configure({ inline: true, allowBase64: true, docPath, previews }),
]
