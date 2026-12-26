// The read-only view of a markdown file. Unlike the rich editor it shows raw
// HTML, so everything is sanitized: a file must not be able to run code, send
// requests elsewhere or imitate the app around it.
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/common'
import { Marked } from 'marked'
import { diagramKind } from './diagrams'
import { diagramFileKind, isDocument } from './files'
import { localPath, resolveImage } from './paths'

const marked = new Marked({ gfm: true })

// ids from a file are prefixed so that they cannot shadow anything.
export const idPrefix = 'user-content-'

const sanitizer = {
  FORBID_TAGS: ['style', 'form', 'button', 'textarea', 'select', 'dialog'],
  FORBID_ATTR: ['style', 'srcset', 'background', 'poster'],
  SANITIZE_NAMED_PROPS: true,
}

const slug = text => text.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/\s/g, '-')

function addHeadingIds(root) {
  const used = new Set()
  const counts = new Map()
  for (const heading of root.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
    const name = slug(heading.textContent)
    let count = counts.get(name) ?? 0
    let id = count ? `${name}-${count}` : name

    // A heading may read like the number of a repeat: A, A, A-1.
    while (used.has(id))
      id = `${name}-${++count}`
    used.add(id)
    counts.set(name, count + 1)
    heading.id = idPrefix + id
  }
}

// renderMarkdown returns the elements to show for the document at docPath.
export function renderMarkdown(body, docPath) {
  // A template is inert, so nothing loads before the addresses are rewritten.
  const template = document.createElement('template')

  template.innerHTML = DOMPurify.sanitize(marked.parse(body, { async: false }), sanitizer)
  const root = template.content

  for (const input of root.querySelectorAll('input')) {
    // Task list boxes are the only inputs that belong in a document.
    if (input.type === 'checkbox') {
      input.disabled = true

      // Screen readers name the box after its task, without the tasks nested in it.
      const task = input.closest('li')?.cloneNode(true)

      task?.querySelectorAll('ul, ol').forEach(list => list.remove())
      input.setAttribute('aria-label', task?.textContent.trim().slice(0, 200) || 'Task')
    }
    else {
      input.remove()
    }
  }

  // Classes from a file could borrow the app's own styles.
  for (const element of root.querySelectorAll('[class]')) {
    const language = element.tagName === 'CODE' && /(?:^|\s)(language-[\w+#.-]+)/.exec(element.className)?.[1]
    if (language)
      element.className = language
    else
      element.removeAttribute('class')
  }

  // Only verso marks what the view has to draw.
  for (const element of root.querySelectorAll('[data-kind], [data-file]')) {
    element.removeAttribute('data-kind')
    element.removeAttribute('data-file')
  }

  for (const image of root.querySelectorAll('img[src]')) {
    const path = localPath(docPath, image.getAttribute('src'))
    const kind = diagramFileKind(path)
    if (kind) {
      // An image of a diagram file: the view draws it in this place.
      const holder = document.createElement('span')

      holder.className = 'diagram'
      holder.dataset.kind = kind
      holder.dataset.file = path
      image.replaceWith(holder)
    }
    else {
      image.setAttribute('src', resolveImage(docPath, image.getAttribute('src')))
    }
  }

  for (const code of root.querySelectorAll('pre > code[class^="language-"]')) {
    const language = code.className.slice('language-'.length)
    const kind = diagramKind(language)
    if (kind) {
      // The view draws these; see diagramsIn().
      const holder = document.createElement('div')
      const block = code.parentElement

      holder.className = 'diagram'
      holder.dataset.kind = kind
      block.replaceWith(holder)
      holder.append(block)
    }
    else if (hljs.getLanguage(language)) {
      code.innerHTML = hljs.highlight(code.textContent, { language }).value
    }
  }

  addHeadingIds(root)

  // A wide table scrolls on its own, like in the rich editor.
  for (const table of root.querySelectorAll('table')) {
    const wrapper = document.createElement('div')

    wrapper.className = 'tableWrapper'
    table.replaceWith(wrapper)
    wrapper.append(table)
  }

  return root
}

// followLink says what a click on an address in the document should do.
export function followLink(docPath, href) {
  if (!href)
    return { type: 'none' }
  if (href.startsWith('#')) {
    let anchor = href.slice(1)
    try {
      anchor = decodeURIComponent(anchor)
    }
    catch { /* a literal percent sign */ }

    return { type: 'anchor', id: anchor.startsWith(idPrefix) ? anchor : idPrefix + anchor }
  }
  if (/^(https?:|mailto:)/i.test(href) || href.startsWith('//'))
    return { type: 'external' }
  if (/^[a-z][a-z0-9+.-]*:/i.test(href))
    return { type: 'none' }

  // A relative address resolves like an image; only other documents can open.
  const path = localPath(docPath, href)

  return isDocument(path) ? { type: 'document', path } : { type: 'none' }
}
