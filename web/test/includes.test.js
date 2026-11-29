import { describe, expect, it, vi } from 'vitest'
import { readsFiles, showDiagram, showDiagramFile } from '@/editor/diagrams'
import { drawAll } from '@/editor/export'
import { includeLoader, includePath } from '@/editor/includes'

describe('PlantUML includes', () => {
  it.each([
    ['d/a.puml', 'b.puml', 'd/b.puml'],
    ['d/a.puml', './s/b.puml', 'd/s/b.puml'],
    ['d/e/a.puml', '../b.puml', 'd/b.puml'],
    ['d/e/a.puml', '..\\b.puml', 'd/b.puml'],
    ['d/a.puml', '/top.puml', 'top.puml'],
    ['d/a.puml', '50% #1?.puml', 'd/50% #1?.puml'],
    ['d/a.puml', '%2e%2e/b.puml', 'd/%2e%2e/b.puml'],
    ['d/a.puml', '../../b.puml', ''],
    ['a.puml', '..\\b.puml', ''],
    ['a.puml', 'https://example.com/b.puml', ''],
    ['a.puml', '//example.com/b.puml', ''],
    ['a.puml', 'C:\\b.puml', ''],
  ])('%s includes %s', (from, name, path) => {
    expect(includePath(from, name)).toBe(path)
  })

  const ask = async (loader, name, from = null) => {
    const ok = vi.fn()
    const fail = vi.fn()

    await loader(name, from, ok, fail)

    return { ok: ok.mock.calls[0], fail: fail.mock.calls[0]?.[0] }
  }

  it('resolves against the diagram, then against the including file', async () => {
    const seen = vi.fn()
    const loader = includeLoader('docs/a.md', async path => ({ content: `file ${path}` }), seen)

    expect((await ask(loader, 'lib/b.puml')).ok).toEqual(['docs/lib/b.puml', 'file docs/lib/b.puml'])
    expect((await ask(loader, 'c.plantuml', 'docs/lib/b.puml')).ok[0]).toBe('docs/lib/c.plantuml')
    expect(seen).toHaveBeenCalledTimes(2)
  })

  it('takes the usual names of include files', async () => {
    const loader = includeLoader('a.puml', async () => ({ content: '' }))

    for (const name of ['b.iuml', 'c.PU', 'd.plantuml', 'e.puml'])
      expect((await ask(loader, name)).ok).toBeTruthy()
  })

  it('reads nothing outside the folder or of another kind', async () => {
    const load = vi.fn()
    const loader = includeLoader('a.puml', load)

    for (const name of ['../x.puml', '/etc/passwd', 'secret.md', 'flow.mmd', 'http://x.test/a.puml'])
      expect((await ask(loader, name)).fail).toBeTruthy()
    expect(load).not.toHaveBeenCalled()
  })

  it('says why a file cannot be included', async () => {
    const loader = includeLoader('a.puml', async () => { throw Object.assign(new Error(), { key: 'not_found' }) })

    expect((await ask(loader, 'gone.puml')).fail).toBe('Cannot include gone.puml. The file no longer exists on disk.')
  })

  it('bounds how many files and how much text one drawing takes', async () => {
    const many = includeLoader('a.puml', async () => ({ content: '' }))
    for (let i = 0; i < 50; i++)
      expect((await ask(many, `${i}.puml`)).ok).toBeTruthy()
    expect((await ask(many, 'more.puml')).fail).toContain('too many')

    const large = includeLoader('a.puml', async () => ({ content: 'x'.repeat(150_000) }))
    expect((await ask(large, '1.puml')).ok).toBeTruthy()
    expect((await ask(large, '2.puml')).fail).toContain('too large')
  })

  it.each([
    ['!include a.puml', true], ['  !include_once a.puml', true], ['!includesub a.puml!P', true],
    ['!theme x from themes', true], ['!theme plain', false], ["' !include a.puml", false],
  ])('%s depends on files: %s', (source, expected) => {
    expect(readsFiles(source)).toBe(expected)
  })

  it('passes on which file a diagram is written in', async () => {
    const render = vi.fn(async () => 'data:image/svg+xml,x')
    const element = document.createElement('div')

    await showDiagram(element, 'plantuml', 'a', { render, path: 'd/page.md' })
    await showDiagramFile(element, 'plantuml', 'e/f.puml', { render, load: async () => ({ content: 'b' }) })
    await drawAll('```puml\nc\n```', 'g/page.md', { render, raster: async () => ({}) })

    expect(render.mock.calls.map(call => call[3])).toEqual(['d/page.md', 'e/f.puml', 'g/page.md'])
  })
})
