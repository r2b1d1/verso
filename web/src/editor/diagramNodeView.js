// A code block in the rich editor, with a button to copy it. Diagrams are edited
// as code, with the drawing underneath.
import { withCopyButton } from './copy'
import { diagramKind, diagramName, onDiagramThemeChange, showDiagram, showDiagramFile } from './diagrams'

const delay = 600 // wait for a pause in typing

export function diagramNodeView({ node }, docPath) {
  const { language } = node.attrs
  const kind = diagramKind(language)
  const block = document.createElement('pre')
  const code = document.createElement('code')

  if (language)
    code.className = `language-${language}`
  block.append(code)

  // Replaced by a new view when the language changes.
  const same = next => next.type === node.type && next.attrs.language === language

  let source = node.textContent
  const wrapped = withCopyButton(block, () => source)
  const view = {
    contentDOM: code,
    // Changes around the code are not edits.
    ignoreMutation: mutation => mutation.type !== 'selection' && !code.contains(mutation.target),
    // The editor leaves clicks on the button alone.
    stopEvent: event => Boolean(event.target.closest?.('.copy-code')),
  }

  if (!kind) {
    return {
      ...view,
      dom: wrapped,
      update(next) {
        if (!same(next))
          return false
        source = next.textContent

        return true
      },
    }
  }

  const dom = document.createElement('div')
  const label = document.createElement('div')
  const preview = document.createElement('div')

  dom.className = 'diagram-editor'
  label.className = 'diagram-label'
  label.textContent = `${diagramName(kind)} diagram`
  preview.className = 'diagram'
  label.contentEditable = preview.contentEditable = 'false'
  dom.append(label, wrapped, preview)

  let timer
  const draw = () => showDiagram(preview, kind, source, { showSource: false, path: docPath })
  const stopListening = onDiagramThemeChange(draw)

  draw()

  return {
    ...view,
    dom,
    update(next) {
      if (!same(next))
        return false
      if (next.textContent !== source) {
        source = next.textContent
        clearTimeout(timer)
        timer = setTimeout(draw, delay)
      }

      return true
    },
    destroy() {
      clearTimeout(timer)
      stopListening()
    },
  }
}

// An image of a diagram file, drawn in place. The file is edited on its own.
export function linkedDiagramView(kind, path, title) {
  const dom = document.createElement('span')

  dom.className = 'diagram linked-diagram'
  dom.title = title
  const draw = () => showDiagramFile(dom, kind, path, { showSource: false })
  const stopListening = onDiagramThemeChange(draw)

  draw()

  return { dom, ignoreMutation: () => true, destroy: stopListening }
}
