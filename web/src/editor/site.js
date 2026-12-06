// The static site option: the site map as rows the dialog edits, and the
// drawing of the site's diagrams as SVG pictures for the server to keep.
import { onWhite, renderDiagram } from './diagrams'

// The site map as a tree the site view edits: its entries, each a page
// {id, page} or a section {id, section, pages}, at any depth. The ids keep
// rows apart while they move; the same file may be listed more than once.

// Sections inside sections, as deep as the server takes them: it reads the
// site map's lists 8 deep, the top one and 7 of sections.
export const maxSections = 7

let lastId = 0
const nextId = () => ++lastId

// The tree of a site map's pages.
export function treeFromPages(pages = []) {
  return pages.map(entry => entry.page !== undefined
    ? { id: nextId(), page: entry.page }
    : { id: nextId(), section: entry.section ?? '', pages: treeFromPages(entry.pages) })
}

// The pages of a site map from the tree, checked with treeProblem.
export function pagesFromTree(tree) {
  return tree.map(entry => entry.page !== undefined
    ? { page: entry.page }
    : { section: entry.section.trim(), pages: pagesFromTree(entry.pages) })
}

export const newPage = page => ({ id: nextId(), page })
export const newSection = (section = '') => ({ id: nextId(), section, pages: [] })

// The rows to show: each entry with its depth (0 at the top), the list that
// holds it and its place there, in reading order.
export function flatten(tree, depth = 0, rows = []) {
  tree.forEach((entry, index) => {
    rows.push({ entry, depth, list: tree, index })
    if (entry.pages)
      flatten(entry.pages, depth + 1, rows)
  })

  return rows
}

// Where the entry with this id is: the list that holds it, its place there,
// and the section that holds the list (null at the top).
function locate(tree, id, parent = null) {
  for (const [index, entry] of tree.entries()) {
    if (entry.id === id)
      return { list: tree, index, parent }
    const found = entry.pages && locate(entry.pages, id, entry)
    if (found)
      return found
  }

  return null
}

// How many levels of sections an entry is: 0 for a page, 1 for a section
// of pages, and so on.
const height = entry => entry.pages ? 1 + Math.max(0, ...entry.pages.map(height)) : 0

// How many sections hold the list that the entry with this id is in.
function depthOf(tree, id) {
  let depth = 0
  for (let at = locate(tree, id); at?.parent; at = locate(tree, at.parent.id))
    depth++

  return depth
}

const contains = (entry, id) => !!entry.pages?.some(inner => inner.id === id || contains(inner, id))

// Moves the entry with id next to the target: 'before' or 'after' it, or into
// it (a section): 'start' or 'inside' (at its end). It reports whether it moved: a section
// cannot go into itself, and sections nest at most maxSections deep.
export function moveEntry(tree, id, targetId, where) {
  if (id === targetId)
    return false
  const from = locate(tree, id)
  const target = locate(tree, targetId)
  if (!from || !target)
    return false
  const entry = from.list[from.index]
  const targetEntry = target.list[target.index]
  const into = where === 'inside' || where === 'start'
  if (contains(entry, targetId) || (into && !targetEntry.pages))
    return false
  const depth = depthOf(tree, targetId) + (into ? 1 : 0)
  if (depth + height(entry) > maxSections)
    return false
  from.list.splice(from.index, 1)
  if (into) {
    targetEntry.pages[where === 'start' ? 'unshift' : 'push'](entry)
    return true
  }
  // Its place again: taking the entry out may have moved the target.
  const at = target.list.findIndex(e => e.id === targetId)
  target.list.splice(where === 'after' ? at + 1 : at, 0, entry)

  return true
}

// The moves the buttons make. Up and down swap with the entry beside it in
// the same list; into puts it at the end of the section above it; out puts it
// after its section.
export function moves(tree, id) {
  const at = locate(tree, id)
  if (!at)
    return {}
  const before = at.list[at.index - 1]
  const after = at.list[at.index + 1]

  return {
    up: before ? () => moveEntry(tree, id, before.id, 'before') : null,
    down: after ? () => moveEntry(tree, id, after.id, 'after') : null,
    into: before?.pages && depthOf(tree, id) + 1 + height(at.list[at.index]) <= maxSections
      ? () => moveEntry(tree, id, before.id, 'inside')
      : null,
    out: at.parent ? () => moveEntry(tree, id, at.parent.id, 'after') : null,
  }
}

export function removeEntry(tree, id) {
  const at = locate(tree, id)
  at?.list.splice(at.index, 1)
}

// The ids of the pages that list a file again: the first listing is the
// file's own page, each later one a copy under its sections' address.
export function repeatedIds(tree) {
  const seen = new Set()
  const repeated = new Set()
  for (const { entry } of flatten(tree)) {
    if (entry.page === undefined)
      continue
    if (seen.has(entry.page))
      repeated.add(entry.id)
    seen.add(entry.page)
  }

  return repeated
}

// What is wrong with the tree, before the server checks it; '' when nothing.
export function treeProblem(tree) {
  const rows = flatten(tree)
  if (!rows.some(({ entry }) => entry.page !== undefined))
    return 'Add the pages of the site.'
  if (tree[0].page === undefined)
    return 'The first entry is the home page, so it must be a page.'
  for (const { entry, depth } of rows) {
    if (!entry.pages)
      continue
    if (!entry.section.trim())
      return 'Every section needs a name.'
    if (!flatten(entry.pages).some(row => row.entry.page !== undefined))
      return `The section ${entry.section.trim()} has no pages.`
    if (depth + 1 > maxSections)
      return `Sections go at most ${maxSections} deep.`
  }

  return ''
}

// The markdown files of the tree that can be pages: not in hidden folders, nor
// in the output folder.
export function markdownFiles(nodes, out = 'site/public') {
  const found = []
  const walk = list => {
    for (const node of list) {
      if (node.name.startsWith('.') || node.path === out)
        continue
      if (node.dir)
        walk(node.children ?? [])
      else if (/\.md$/i.test(node.path))
        found.push(node.path)
    }
  }
  walk(nodes)

  return found.sort()
}

// The SVG text of a picture address made by svgImageSource.
export function svgText(address) {
  const comma = address.indexOf(',')
  if (!address.startsWith('data:image/svg+xml') || comma < 0)
    throw new Error('The diagram engine returned no SVG drawing.')

  return decodeURIComponent(address.slice(comma + 1))
}

// Draws the diagrams that have no picture yet, in the light theme on white so
// they read on light and dark pages, and saves each. One that fails is
// reported and left out: the site then shows its code.
export async function drawSite(diagrams, { save, render = renderDiagram, progress = () => {} }) {
  const missing = diagrams.filter(diagram => !diagram.drawn)
  const failed = []
  for (const [index, { key, kind, source, path }] of missing.entries()) {
    progress(index, missing.length)
    try {
      await save(key, onWhite(svgText(await render(kind, source, false, path))))
    }
    catch (error) {
      failed.push({ kind, path, reason: error?.data?.detail ?? error?.message ?? String(error) })
    }
  }
  progress(missing.length, missing.length)

  return { drawn: missing.length - failed.length, failed }
}

// The theme choices: the default is listed once, as "book (default)", and its
// value is empty so that choosing it leaves `theme` out of the site map.
export function themeItems(themes, defaultTheme) {
  return themes.map(name => name === defaultTheme ? { title: `${name} (default)`, value: '' } : { title: name, value: name })
}
