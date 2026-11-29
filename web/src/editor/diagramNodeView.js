// A code block in the rich editor. Diagrams are edited as code, with the
// drawing underneath; other code blocks look as usual.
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

  if (!kind)
    return { dom: block, contentDOM: code, update: same }

  const dom = document.createElement('div')
  const label = document.createElement('div')
  const preview = document.createElement('div')

  dom.className = 'diagram-editor'
  label.className = 'diagram-label'
  label.textContent = `${diagramName(kind)} diagram`
  preview.className = 'diagram'
  label.contentEditable = preview.contentEditable = 'false'
  dom.append(label, block, preview)

  let source = node.textContent
  let timer
  const draw = () => showDiagram(preview, kind, source, { showSource: false, path: docPath })
  const stopListening = onDiagramThemeChange(draw)

  draw()

  return {
    dom,
    contentDOM: code,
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
    // Changes to the drawing are not edits.
    ignoreMutation: mutation => mutation.type !== 'selection' && !code.contains(mutation.target),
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
