import { Editor } from '@tiptap/core'
import { describe, expect, it } from 'vitest'
import { diagramKind, diagramTemplates, onWhite, plantumlLines, showDiagram, showDiagramFile, svgImageSource } from '@/editor/diagrams'
import { createExtensions } from '@/editor/extensions'
import { findLoss } from '@/editor/guard'
import { renderMarkdown } from '@/editor/render'

describe('diagrams', () => {
  it.each([['mermaid', 'mermaid'], ['Mermaid', 'mermaid'], ['plantuml', 'plantuml'], ['puml', 'plantuml'], ['go', null], [null, null], ['constructor', null]])(
    'language %s', (language, kind) => {
      expect(diagramKind(language)).toBe(kind)
    })

  it('adds the PlantUML start and end lines only when missing', () => {
    expect(plantumlLines('a -> b\n')).toEqual(['@startuml', 'a -> b', '@enduml'])
    expect(plantumlLines('@startmindmap\n* a\n@endmindmap')).toEqual(['@startmindmap', '* a', '@endmindmap'])
  })

  it('gives a drawing a pixel size and keeps it inside an image address', () => {
    const src = svgImageSource('<svg xmlns="http://www.w3.org/2000/svg" width="100%" style="max-width: 20px;" viewBox="0 0 20.5 10"><script>x</script></svg>')

    expect(src.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true)
    expect(decodeURIComponent(src)).toContain('width="21"')
    expect(decodeURIComponent(src)).toContain('height="10"')
    expect(() => svgImageSource('<html></html>')).toThrow()
  })

  it('puts a white background behind a drawing', () => {
    expect(onWhite('<svg a="1"><g/></svg>')).toBe('<svg a="1"><rect width="100%" height="100%" fill="#fff"/><g/></svg>')
  })

  it('shows an image, or the error with the code, as text', async () => {
    const element = document.createElement('div')

    await showDiagram(element, 'mermaid', 'x', { render: async () => 'data:image/svg+xml,x' })
    expect(element.querySelector('img').alt).toBe('Mermaid diagram')

    await showDiagram(element, 'mermaid', '<b>bad</b>', { render: async () => { throw new Error('<img src=x>') } })
    expect(element.querySelector('img, b')).toBeNull()
    expect(element.querySelector('pre').textContent).toBe('<b>bad</b>')
    expect(element.textContent).toContain('<img src=x>')
  })

  it('does not let a slow drawing replace a newer one', async () => {
    const element = document.createElement('div')
    let release
    const slow = showDiagram(element, 'mermaid', 'old', { render: () => new Promise(resolve => { release = resolve }) })

    await showDiagram(element, 'mermaid', 'new', { render: async () => 'data:image/svg+xml,new' })
    release('data:image/svg+xml,old')
    await slow
    expect(element.querySelector('img').getAttribute('src')).toBe('data:image/svg+xml,new')
  })

  it('marks diagram blocks in the view, and nothing a file claims itself', () => {
    const holder = document.createElement('div')

    holder.append(renderMarkdown('```mermaid\nA-->B\n```\n\n```puml\na->b\n```\n\n<div class="diagram" data-kind="mermaid">x</div>', 'a.md'))
    expect([...holder.querySelectorAll('[data-kind]')].map(e => [e.dataset.kind, e.textContent]))
      .toEqual([['mermaid', 'A-->B\n'], ['plantuml', 'a->b\n']])
  })

  const holderFor = (body, path = 'docs/a.md') => {
    const holder = document.createElement('div')
    holder.append(renderMarkdown(body, path))

    return holder
  }

  it('draws a linked diagram file where its image stands', () => {
    const view = holderFor('![Flow](../art/my%20flow.mmd) ![S](s.puml?x#y) ![i](pic.png) ![far](https://x.test/a.mmd) ![out](../../a.mmd)')

    expect([...view.querySelectorAll('.diagram')].map(e => [e.dataset.kind, e.dataset.file]))
      .toEqual([['mermaid', 'art/my flow.mmd'], ['plantuml', 'docs/s.puml']])
    expect(view.querySelectorAll('img')).toHaveLength(3)
  })

  it('ignores a file marker written by the document itself', () => {
    const view = holderFor('<span class="diagram" data-kind="mermaid" data-file="secret.mmd">x</span>')

    expect(view.querySelector('[data-file], [data-kind], .diagram')).toBeNull()
  })

  it('loads a linked file, and says when it cannot', async () => {
    const element = document.createElement('span')

    await showDiagramFile(element, 'mermaid', 'a.mmd', { load: async () => ({ content: 'graph' }), render: async (_, source) => `data:image/svg+xml,${source}` })
    expect(element.querySelector('img').getAttribute('src')).toBe('data:image/svg+xml,graph')

    await showDiagramFile(element, 'mermaid', 'gone.mmd', { load: async () => { throw Object.assign(new Error(), { key: 'not_found' }) } })
    expect(element.textContent).toBe('Cannot show gone.mmd. The file no longer exists on disk.')
  })

  it('keeps a linked diagram image in the markdown, and draws nothing while checking', () => {
    const body = '![Flow](flow.mmd)'
    const editor = new Editor({ extensions: createExtensions('a.md'), content: body, contentType: 'markdown' })

    expect(findLoss(body)).toBeNull()
    expect(editor.getMarkdown()).toBe(body)
    expect(editor.view.dom.querySelector('.diagram')).toBeNull()
    editor.destroy()
  })

  it('are edited as code and saved unchanged', () => {
    for (const { language, source } of diagramTemplates) {
      const body = `\`\`\`${language}\n${source}\n\`\`\``
      const editor = new Editor({ extensions: createExtensions('a.md'), content: body, contentType: 'markdown' })

      expect(findLoss(body)).toBeNull()
      expect(editor.getMarkdown()).toBe(body)
      editor.destroy()
    }
  })
})
