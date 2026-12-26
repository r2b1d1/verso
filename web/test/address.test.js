import { describe, expect, it } from 'vitest'
import { parseAddress } from '@/editor/address'
import { idPrefix, renderMarkdown } from '@/editor/render'

describe('the address', () => {
  it('names a code, a file and a heading', () => {
    expect(parseAddress('#code=ABC&file=docs%2Fmy+plan.md&heading=risks'))
      .toEqual({ code: 'ABC', file: 'docs/my plan.md', heading: 'risks' })
    expect(parseAddress('#file=a.md')).toEqual({ code: '', file: 'a.md', heading: '' })
    expect(parseAddress('')).toEqual({ code: '', file: '', heading: '' })
  })
})

describe('heading names', () => {
  it('are never the same twice', () => {
    const ids = [...renderMarkdown('# A\n\n# A\n\n# A-1\n\n# A', 'x.md').querySelectorAll('h1')]
      .map(h => h.id.slice(idPrefix.length))

    expect(ids).toEqual(['a', 'a-1', 'a-1-1', 'a-2'])
  })
})
