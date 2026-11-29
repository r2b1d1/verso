// Export as PDF. mdtap writes the file; only the browser can draw diagrams (and
// SVG pictures), so they go along as pictures.
import { renderDiagram } from './diagrams'
import { diagramFileKind } from './files'
import { renderMarkdown } from './render'

const maxDiagrams = 200
const scale = 3 // sharp on paper
const maxSide = 4000
const timeout = 60_000

// A picture of the address, as base64 PNG on white, with its width on screen.
export async function rasterize(address) {
  const image = new Image()

  image.src = address
  await image.decode()
  const { naturalWidth: width, naturalHeight: height } = image
  if (!width || !height)
    throw new Error('The picture has no size of its own.')

  const zoom = Math.min(scale, maxSide / Math.max(width, height))
  const canvas = document.createElement('canvas')

  canvas.width = Math.ceil(width * zoom)
  canvas.height = Math.ceil(height * zoom)
  const context = canvas.getContext('2d')

  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(image, 0, 0, canvas.width, canvas.height)

  return { png: canvas.toDataURL('image/png').split(',')[1], width }
}

// What the document shows that has to be drawn here. content is markdown without
// frontmatter, or the code of a diagram file.
export function drawings(content, path) {
  const kind = diagramFileKind(path)
  if (kind)
    return [{ kind, file: path, source: content }]

  const found = new Map()
  const view = renderMarkdown(content, path)
  for (const holder of view.querySelectorAll('.diagram[data-kind]')) {
    const { kind, file } = holder.dataset
    const source = holder.textContent

    found.set(file ?? `${kind}\n${source}`, file ? { kind, file } : { kind, source })
  }
  for (const image of view.querySelectorAll('img[src^="/api/asset?"]')) {
    const file = new URL(image.getAttribute('src'), 'http://local').searchParams.get('path')
    if (/\.svg$/i.test(file))
      found.set(file, { file, address: image.getAttribute('src') })
  }

  return [...found.values()].slice(0, maxDiagrams)
}

// Draws them in the light theme. One that fails is left out: the PDF then says
// so and shows its code.
export async function drawAll(content, path, { load, render = renderDiagram, raster = rasterize } = {}) {
  const pictures = []
  for (const { kind, file, source, address } of drawings(content, path)) {
    try {
      const draw = async () => raster(address ?? await render(kind, source ?? (await load(file)).content, false, file ?? path))
      let timer
      const late = new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('Drawing took too long.')), timeout) })
      const picture = await Promise.race([draw(), late]).finally(() => clearTimeout(timer))

      pictures.push({ kind: file ? '' : kind, source: file ?? source, ...picture })
    }
    catch (error) {
      console.warn('mdtap: cannot draw for the PDF', file ?? kind, error)
    }
  }

  return pictures
}

// Offers the blob as a file to save.
export function download(blob, name) {
  const link = document.createElement('a')

  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
}

export const pdfName = path => `${path.split('/').pop().replace(/\.[^.]+$/, '')}.pdf`
