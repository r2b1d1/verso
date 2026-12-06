const diagramTypes = { mmd: 'mermaid', mermaid: 'mermaid', puml: 'plantuml', plantuml: 'plantuml' }

// The diagram engine for a diagram file, or null for any other path.
export function diagramFileKind(path) {
  const extension = /\.([a-z]+)$/i.exec(path ?? '')?.[1].toLowerCase()

  return Object.hasOwn(diagramTypes, extension ?? '') ? diagramTypes[extension] : null
}

// A markdown or diagram file: what verso lists, opens and edits.
export const isDocument = path => /\.md$/i.test(path) || diagramFileKind(path) !== null

// newFilePath completes what was typed into the path of a new document, or
// returns '' while no file is named yet. Without a known extension it is a
// markdown file. The server decides what is allowed.
export function newFilePath(typed) {
  const path = (typed ?? '').trim().replace(/^\/+/, '')
  if (!path || path.endsWith('/'))
    return ''

  return isDocument(path) ? path : `${path}.md`
}

// The folder of a path with its trailing slash, or '' at the top.
export const folderOf = path => path.slice(0, path.lastIndexOf('/') + 1)

// Every folder above a path, outermost first.
export const foldersAbove = path => path.split('/').slice(0, -1).map((_, i, parts) => parts.slice(0, i + 1).join('/'))
