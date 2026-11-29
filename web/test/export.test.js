import { describe, expect, it, vi } from 'vitest'
import { drawAll, drawings, pdfName } from '@/editor/export'

const document_ = [
  '```mermaid', 'flowchart LR', '  A --> B', '```', '',
  '```PlantUML', 'A -> B', '```', '',
  '```mermaid', 'flowchart LR', '  A --> B', '```', '',
  '```js', 'code()', '```', '',
  '![flow](../d/flow.mmd) ![logo](logo.svg) ![photo](p.png) ![far](https://example.com/x.svg)', '',
].join('\n')

describe('PDF export', () => {
  it('lists each diagram and SVG picture of the folder once', () => {
    expect(drawings(document_, 'notes/today.md')).toEqual([
      { kind: 'mermaid', source: 'flowchart LR\n  A --> B\n' },
      { kind: 'plantuml', source: 'A -> B\n' },
      { kind: 'mermaid', file: 'd/flow.mmd' },
      { file: 'notes/logo.svg', address: '/api/asset?path=notes%2Flogo.svg' },
    ])
  })

  it('takes a diagram file as one drawing', () => {
    expect(drawings('A -> B', 'a/b.puml')).toEqual([{ kind: 'plantuml', file: 'a/b.puml', source: 'A -> B' }])
  })

  it('draws in the light theme and leaves out what fails', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    const render = vi.fn(async (kind) => {
      if (kind === 'plantuml')
        throw new Error('bad')

      return 'data:drawing'
    })
    const raster = async address => ({ png: address, width: 10 })
    const load = async () => ({ content: 'flowchart TD' })
    const pictures = await drawAll(document_, 'notes/today.md', { load, render, raster })

    expect(render).toHaveBeenCalledWith('mermaid', 'flowchart TD', false, 'd/flow.mmd')
    expect(pictures).toEqual([
      { kind: 'mermaid', source: 'flowchart LR\n  A --> B\n', png: 'data:drawing', width: 10 },
      { kind: '', source: 'd/flow.mmd', png: 'data:drawing', width: 10 },
      { kind: '', source: 'notes/logo.svg', png: '/api/asset?path=notes%2Flogo.svg', width: 10 },
    ])
  })

  it('names the PDF after the file', () => {
    expect(pdfName('a/b/My notes.v2.md')).toBe('My notes.v2.pdf')
    expect(pdfName('flow.puml')).toBe('flow.pdf')
  })
})
