// Decides whether a markdown body survives a trip through the rich editor.
import { Editor } from '@tiptap/core'
import { Marked } from 'marked'
import { createExtensions } from './extensions'

const maxChecked = 500_000

// A private instance: the editor teaches its own parser extra syntax.
const marked = new Marked({ gfm: true })

const blockTags = 'p|ul|ol|li|h[1-6]|blockquote|pre|table|thead|tbody|tr|th|td|hr|br|div'
const aroundBlocks = new RegExp(` ?(</?(?:${blockTags})(?: [^<>]*)?>) ?`, 'g')

export function roundTrip(body) {
  const editor = new Editor({ extensions: createExtensions(), content: body, contentType: 'markdown' })
  try {
    return editor.getMarkdown()
  }
  finally {
    editor.destroy()
  }
}

// A template is inert: nothing in it loads or runs.
function render(body) {
  const template = document.createElement('template')

  template.innerHTML = marked.parse(body, { async: false })

  return template.content
}

const escape = text => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

function serialize(node, pre = false) {
  if (node.nodeType === Node.TEXT_NODE)
    return escape(pre ? node.data : node.data.replace(/[ \t\r\n]+/g, ' '))
  if (node.nodeType === Node.COMMENT_NODE)
    return `<!--${escape(node.data.trim())}-->`

  const tag = node.nodeName.toLowerCase()
  const inPre = pre || tag === 'pre'
  let children = [...node.childNodes]

  // Tight and loose lists differ only in this paragraph.
  if (tag === 'li') {
    const paragraphs = children.filter(child => child.nodeName === 'P')
    if (paragraphs.length === 1)
      children = children.flatMap(child => child === paragraphs[0] ? [...child.childNodes] : [child])
  }

  let inner = children.map(child => serialize(child, inPre)).join('')
  if (node.nodeType !== Node.ELEMENT_NODE)
    return inner
  if (tag === 'pre')
    inner = inner.replace(/\n(?=(<\/code>)?$)/, '')

  const attributes = [...node.attributes].map(a => ` ${a.name}="${escape(a.value)}"`).sort().join('')

  return `<${tag}${attributes}>${inner}</${tag}>`
}

// The meaning of a markdown text, ignoring differences of style.
export const canonical = body => serialize(render(body)).replace(aroundBlocks, '$1').trim()

const withoutCode = body => body
  .replace(/^ {0,3}(`{3,}|~{3,})[\s\S]*?^ {0,3}\1/gm, '')
  .replace(/`[^`\n]*`/g, '')

// Definitions that nothing uses render as nothing, and would silently vanish.
function hasHiddenDefinitions(body) {
  const definitions = Object.entries(marked.lexer(body).links)
  if (!definitions.length)
    return false

  const used = new Set([...render(body).querySelectorAll('a[href], img[src]')]
    .map(element => element.getAttribute('href') ?? element.getAttribute('src')))

  return definitions.some(([label, { href }]) =>
    label.startsWith('//') || !used.has(encodeURI(href).replace(/%25/g, '%')))
}

// findLoss returns null when rich editing is safe, otherwise a reason key.
export function findLoss(body) {
  if (body.length > maxChecked)
    return 'large'
  try {
    if (/\[\^[^\]\s]+\]/.test(withoutCode(body)))
      return 'footnotes'
    if (hasHiddenDefinitions(body))
      return 'definitions'

    return canonical(body) === canonical(roundTrip(body)) ? null : 'changed'
  }
  catch (error) {
    console.warn('mdtap: rich editor check failed', error)

    return 'error'
  }
}
