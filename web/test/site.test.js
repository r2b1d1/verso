import { describe, expect, it } from 'vitest'
import { drawSite, flatten, markdownFiles, maxSections, moveEntry, moves, newPage, newSection, pagesFromTree, removeEntry, repeatedIds, svgText, themeItems, treeFromPages, treeProblem } from '@/editor/site'

describe('site map tree', () => {
  const pages = [
    { page: 'README.md' },
    { section: 'Guide', pages: [{ page: 'guide/a.md' }, { section: 'Deep', pages: [{ page: 'guide/b.md' }] }] },
    { section: 'More', pages: [{ page: 'README.md' }] },
  ]
  // The tree as names, to compare shapes.
  const names = tree => tree.map(e => e.pages ? { [e.section]: names(e.pages) } : e.page)
  const find = (tree, name) => flatten(tree).find(({ entry }) => entry.page === name || entry.section === name).entry

  it('round-trips nested sections and repeated files', () => {
    const tree = treeFromPages(pages)
    expect(pagesFromTree(tree)).toEqual(pages)
    expect(flatten(tree).map(({ entry, depth }) => [entry.page ?? entry.section, depth]))
      .toEqual([['README.md', 0], ['Guide', 0], ['guide/a.md', 1], ['Deep', 1], ['guide/b.md', 2], ['More', 0], ['README.md', 1]])
    const ids = new Set(flatten(tree).map(({ entry }) => entry.id))
    expect(ids.size).toBe(7)
  })

  it('marks the later listings of a file', () => {
    const tree = treeFromPages(pages)
    const rows = flatten(tree)
    expect([...repeatedIds(tree)]).toEqual([rows[6].entry.id])
  })

  it('moves entries before, after and into sections, at any depth', () => {
    const tree = treeFromPages(pages)
    expect(moveEntry(tree, find(tree, 'guide/b.md').id, find(tree, 'More').id, 'inside')).toBe(true)
    expect(moveEntry(tree, find(tree, 'More').id, find(tree, 'Guide').id, 'before')).toBe(true)
    expect(moveEntry(tree, find(tree, 'guide/a.md').id, find(tree, 'README.md').id, 'after')).toBe(true)
    expect(names(tree)).toEqual(['README.md', 'guide/a.md', { More: ['README.md', 'guide/b.md'] }, { Guide: [{ Deep: [] }] }])
    expect(moveEntry(tree, find(tree, 'guide/a.md').id, find(tree, 'Deep').id, 'start')).toBe(true)
    expect(names(tree)[2]).toEqual({ Guide: [{ Deep: ['guide/a.md'] }] })
  })

  it('refuses a section into itself and pages as targets of inside', () => {
    const tree = treeFromPages(pages)
    expect(moveEntry(tree, find(tree, 'Guide').id, find(tree, 'Deep').id, 'inside')).toBe(false)
    expect(moveEntry(tree, find(tree, 'Guide').id, find(tree, 'guide/b.md').id, 'after')).toBe(false)
    expect(moveEntry(tree, find(tree, 'guide/a.md').id, find(tree, 'guide/b.md').id, 'inside')).toBe(false)
    expect(pagesFromTree(tree)).toEqual(pages)
  })

  it('keeps sections within the depth the server reads', () => {
    let pagesDeep = [{ page: 'x.md' }]
    for (let level = maxSections; level >= 1; level--)
      pagesDeep = [{ section: `S${level}`, pages: pagesDeep }]
    const tree = [newPage('README.md'), ...treeFromPages(pagesDeep), newSection('T')]
    expect(treeProblem(tree)).toMatch(/T has no pages/)
    tree.pop()
    expect(treeProblem(tree)).toBe('')
    const extra = newSection('Extra')
    tree.push(extra)
    // S7 is as deep as a section goes: nothing with sections goes into it.
    expect(moveEntry(tree, extra.id, find(tree, `S${maxSections}`).id, 'inside')).toBe(false)
    expect(moveEntry(tree, find(tree, 'README.md').id, find(tree, 'x.md').id, 'after')).toBe(true)
  })

  it('offers the button moves that apply', () => {
    const tree = treeFromPages(pages)
    const a = find(tree, 'guide/a.md')
    let m = moves(tree, a.id)
    expect([!!m.up, !!m.down, !!m.into, !!m.out]).toEqual([false, true, false, true])
    m.out()
    expect(names(tree)[2]).toBe('guide/a.md')
    m = moves(tree, find(tree, 'More').id)
    m.up()
    m = moves(tree, a.id)
    expect(!!m.into).toBe(true)
    m.into()
    expect(names(tree)).toEqual(['README.md', { Guide: [{ Deep: ['guide/b.md'] }] }, { More: ['README.md', 'guide/a.md'] }])
    removeEntry(tree, a.id)
    expect(names(tree)[2]).toEqual({ More: ['README.md'] })
  })

  it('checks the tree', () => {
    expect(treeProblem([])).toMatch(/Add the pages/)
    expect(treeProblem(treeFromPages([{ section: 'S', pages: [{ page: 'a.md' }] }]))).toMatch(/home page/)
    expect(treeProblem(treeFromPages([{ page: 'a.md' }, { section: ' ', pages: [{ page: 'b.md' }] }]))).toMatch(/name/)
    expect(treeProblem(treeFromPages([{ page: 'a.md' }, { section: 'S', pages: [{ section: 'T', pages: [] }] }]))).toMatch(/S has no pages/)
    expect(treeProblem(treeFromPages([{ page: 'a.md' }, { section: ' S ', pages: [{ page: 'a.md' }] }]))).toBe('')
    expect(pagesFromTree(treeFromPages([{ page: 'a.md' }, { section: ' S ', pages: [{ page: 'a.md' }] }]))[1].section).toBe('S')
  })
})

describe('markdownFiles', () => {
  it('lists markdown outside hidden and output folders', () => {
    const nodes = [
      { name: 'README.md', path: 'README.md' },
      { name: 'flow.mmd', path: 'flow.mmd' },
      { name: '.mdtap', path: '.mdtap', dir: true, children: [{ name: 'x.md', path: '.mdtap/x.md' }] },
      { name: 'site', path: 'site', dir: true, children: [
        { name: 'public', path: 'site/public', dir: true, children: [{ name: 'y.md', path: 'site/public/y.md' }] },
        { name: 'notes.md', path: 'site/notes.md' },
      ] },
      { name: 'guide', path: 'guide', dir: true, children: [{ name: 'a.MD', path: 'guide/a.MD' }] },
    ]
    expect(markdownFiles(nodes, 'site/public')).toEqual(['README.md', 'guide/a.MD', 'site/notes.md'])
  })
})

describe('drawSite', () => {
  const picture = svg => `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`

  it('draws the missing diagrams on white and reports failures', async () => {
    const saved = []
    const diagrams = [
      { key: 'k1', kind: 'mermaid', source: 'graph TD; A-->B', path: 'a.md', drawn: false },
      { key: 'k2', kind: 'plantuml', source: 'A -> B', path: 'b.md', drawn: true },
      { key: 'k3', kind: 'mermaid', source: 'bad', path: 'c.md', drawn: false },
    ]
    const render = async (kind, source, dark) => {
      expect(dark).toBe(false)
      if (source === 'bad')
        throw new Error('Parse error')

      return picture('<svg xmlns="http://www.w3.org/2000/svg"><g/></svg>')
    }
    const result = await drawSite(diagrams, { render, save: async (key, svg) => saved.push([key, svg]) })
    expect(result).toEqual({ drawn: 1, failed: [{ kind: 'mermaid', path: 'c.md', reason: 'Parse error' }] })
    expect(saved).toEqual([['k1', '<svg xmlns="http://www.w3.org/2000/svg"><rect width="100%" height="100%" fill="#fff"/><g/></svg>']])
  })

  it('refuses what is not an SVG picture', () => {
    expect(() => svgText('data:image/png;base64,AAAA')).toThrow()
  })
})

describe('theme choices', () => {
  it('lists the default once, with an empty value', () => {
    expect(themeItems(['book', 'hextra', 'hudocs', 'lotusdocs'], 'book')).toEqual([
      { title: 'book (default)', value: '' },
      { title: 'hextra', value: 'hextra' },
      { title: 'hudocs', value: 'hudocs' },
      { title: 'lotusdocs', value: 'lotusdocs' },
    ])
  })
})
