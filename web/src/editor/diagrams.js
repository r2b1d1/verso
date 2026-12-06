// Draws mermaid and PlantUML diagrams in the browser; nothing is sent anywhere.
// A drawing is shown as an image, so whatever a diagram source puts into its
// SVG cannot run, load other things or touch the page.
import { api } from '@/api'
import { errorText } from '@/messages'
import { includeLoader } from './includes'

const kinds = { mermaid: 'mermaid', plantuml: 'plantuml', puml: 'plantuml' }
const names = { mermaid: 'Mermaid', plantuml: 'PlantUML' }

const maxSource = 50_000
const timeout = 30_000
const maxCached = 50
// Not a folder named "vendor": "go install" would leave it out.
const engineFolder = '/engines/plantuml/'

// Fonts of the page are not available inside an image.
const fontFamily = 'Arial, Helvetica, sans-serif'

export const diagramTemplates = [
  { language: 'mermaid', title: 'Mermaid diagram', source: 'flowchart LR\n  A[Start] --> B[Finish]' },
  { language: 'plantuml', title: 'PlantUML diagram', source: '@startuml\nAlice -> Bob : Hello\n@enduml' },
]

export function diagramKind(language) {
  const name = String(language ?? '').toLowerCase()

  return Object.hasOwn(kinds, name) ? kinds[name] : null
}

export const diagramName = kind => names[kind]

// PlantUML needs its start and end lines, which short snippets often leave out.
export function plantumlLines(source) {
  const lines = source.replace(/\n+$/, '').split('\n')

  return /^\s*@start/m.test(source) ? lines : ['@startuml', ...lines, '@enduml']
}

// An image needs a size in pixels; mermaid gives a relative one.
export function svgImageSource(svg) {
  const parsed = new DOMParser().parseFromString(svg, 'image/svg+xml')
  const root = parsed.documentElement
  if (root.nodeName !== 'svg' || parsed.getElementsByTagName('parsererror').length)
    throw new Error('The diagram engine returned an unreadable drawing.')

  const [, , width, height] = (root.getAttribute('viewBox') ?? '').trim().split(/[\s,]+/).map(Number)
  if (width > 0 && height > 0 && !/^[\d.]+(px)?$/.test(root.getAttribute('width') ?? '')) {
    root.setAttribute('width', String(Math.ceil(width)))
    root.setAttribute('height', String(Math.ceil(height)))
    root.style.removeProperty('max-width')
  }

  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(root))}`
}

let dark = false
const listeners = new Set()

export function setDiagramTheme(value) {
  if (value === dark)
    return
  dark = value
  for (const listener of listeners)
    listener()
}

// Returns the function that stops listening.
export function onDiagramThemeChange(listener) {
  listeners.add(listener)

  return () => { listeners.delete(listener) }
}

let drawn = 0

async function mermaid(source, isDark) {
  const { default: engine } = await import('mermaid')

  engine.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    suppressErrorRendering: true,
    theme: isDark ? 'dark' : 'default',
    fontFamily,
    // Text in SVG elements, not embedded HTML, displays reliably in an image.
    htmlLabels: false,
    flowchart: { htmlLabels: false },
  })
  const { svg } = await engine.render(`verso-diagram-${++drawn}`, source)

  return svg
}

let plantumlEngine

function loadScript(src) {
  return new Promise((resolve, reject) => {
    const script = document.createElement('script')

    script.src = src
    script.onload = resolve
    script.onerror = () => reject(new Error('Cannot load the PlantUML engine.'))
    document.head.append(script)
  })
}

function loadPlantuml() {
  plantumlEngine ??= (async () => {
    // Where the engine looks for themes and icons.
    globalThis.PLANTUML_STDLIB_BASE = engineFolder
    await loadScript(`${engineFolder}viz-global.js`)
    const url = `${engineFolder}plantuml.js`

    return import(/* @vite-ignore */ url)
  })().catch(error => {
    plantumlEngine = undefined
    throw error
  })

  return plantumlEngine
}

// A "!theme" picks its own colors, made for a light page and often without a
// background, so it is drawn light on white.
export const onWhite = svg => svg.replace(/<svg\b[^>]*>/, '$&<rect width="100%" height="100%" fill="#fff"/>')

const hasTheme = text => /^\s*!theme\b/m.test(text)

// Whether a drawing depends on files, which can change at any time.
export const readsFiles = source => /^\s*!(include|theme\b.*\bfrom\b)/m.test(source)

async function plantuml(source, isDark, path) {
  const engine = await loadPlantuml()
  let themed = hasTheme(source)

  // Drawings are made one at a time, so the engine's one loader serves this one.
  const draw = darkColors => {
    globalThis.PLANTUML_FILE_LOADER = includeLoader(path, api.getInclude, text => { themed ||= hasTheme(text) })

    return new Promise((resolve, reject) => {
      engine.renderToString(plantumlLines(source), resolve, message => reject(new Error(message)), { dark: darkColors })
    })
  }
  const askedDark = isDark && !themed
  let svg = await draw(askedDark)
  // An included file turned out to set a theme.
  if (askedDark && themed)
    svg = await draw(false)

  return isDark && themed ? onWhite(svg) : svg
}

const engines = { mermaid, plantuml }
const cache = new Map()
let queue = Promise.resolve()

function limited(promise) {
  let timer

  return Promise.race([
    promise,
    new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('Drawing took too long.')), timeout) }),
  ]).finally(() => clearTimeout(timer))
}

// Both engines keep global state, so diagrams are drawn one at a time.
// path is the file the source is written in, which includes are relative to.
export function renderDiagram(kind, source, isDark = dark, path = '') {
  if (source.length > maxSource)
    return Promise.reject(new Error('The diagram is too large to draw.'))

  const fresh = kind === 'plantuml' && readsFiles(source)
  const key = JSON.stringify([kind, isDark, source, fresh ? path : ''])
  let result = cache.get(key)
  if (!result) {
    result = queue.then(() => limited(engines[kind](source, isDark, path))).then(svgImageSource)
    queue = result.catch(() => {})
    cache.set(key, result)
    // One that read files is only shared while it is being drawn.
    const forget = () => cache.delete(key)
    result.then(fresh ? forget : undefined, forget)
    if (cache.size > maxCached)
      cache.delete(cache.keys().next().value)
  }

  return result
}

const paragraph = (className, text) => {
  const element = document.createElement('p')

  element.className = className
  element.textContent = text

  return element
}

const latest = new WeakMap()

// Fills element with the drawing of source, or with what is wrong with it.
// showSource adds the code to a failure, for places that do not show it already.
export async function showDiagram(element, kind, source, { showSource = true, render = renderDiagram, path = '' } = {}) {
  const request = Symbol('drawing')

  latest.set(element, request)
  if (!source.trim()) {
    element.replaceChildren(paragraph('diagram-status', 'Empty diagram.'))

    return
  }
  // An existing drawing stays until its replacement is ready.
  if (!element.querySelector(':scope > img'))
    element.replaceChildren(paragraph('diagram-status', `Drawing ${names[kind]} diagram…`))

  try {
    const src = await render(kind, source, undefined, path)
    if (latest.get(element) !== request)
      return
    const image = document.createElement('img')

    image.alt = `${names[kind]} diagram`
    image.src = src
    element.replaceChildren(image)
  }
  catch (error) {
    if (latest.get(element) !== request)
      return
    const parts = [paragraph('diagram-error', `Cannot draw this ${names[kind]} diagram.\n${error?.message ?? error}`)]
    if (showSource) {
      const block = document.createElement('pre')

      block.textContent = source
      parts.push(block)
    }
    element.replaceChildren(...parts)
  }
}

// Fills element with the drawing of a diagram file that a document links to.
export async function showDiagramFile(element, kind, path, { load = api.getFile, ...options } = {}) {
  let file
  try {
    file = await load(path)
  }
  catch (error) {
    latest.set(element, Symbol('failed'))
    element.replaceChildren(paragraph('diagram-error', `Cannot show ${path}. ${errorText(error)}`))

    return
  }

  return showDiagram(element, kind, file.content, { ...options, path })
}
