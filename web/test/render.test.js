import { describe, expect, it } from 'vitest'
import { followLink, renderMarkdown } from '@/editor/render'

function html(body, path = 'docs/a.md') {
  const holder = document.createElement('div')
  holder.append(renderMarkdown(body, path))

  return holder
}

describe('view', () => {
  it('shows what the rich editor cannot keep', () => {
    const view = html('<details><summary>More</summary>\n\nhidden\n\n</details>\n\n<p align="center">c</p> <kbd>K</kbd>')

    expect(view.querySelector('details summary').textContent).toBe('More')
    expect(view.querySelector('p[align="center"]')).not.toBeNull()
    expect(view.querySelector('kbd')).not.toBeNull()
  })

  it.each([
    '<script>alert(1)</script>',
    '<img src=x onerror="alert(1)">',
    '<a href="javascript:alert(1)">x</a>',
    '[x](javascript:alert(1))',
    '<iframe src="https://x.test"></iframe>',
    '<form action="https://x.test"><input name="password" type="password"><button>go</button></form>',
    '<style>body{display:none}</style>',
    '<div style="position:fixed;inset:0">cover</div>',
    '<div class="v-overlay">cover</div>',
    '<meta http-equiv="refresh" content="0;url=https://x.test">',
    '<svg><a xlink:href="javascript:alert(1)"><text>x</text></a></svg>',
    '<img srcset="https://x.test/a.png 1x">',
  ])('neutralizes %s', body => {
    const view = html(body)
    const bad = 'script, iframe, form, button, style, meta, input, [onerror], [style], [class], [srcset]'

    expect(view.querySelector(bad)).toBeNull()
    expect(view.innerHTML).not.toContain('javascript:')
  })

  it('shows task boxes that cannot be changed', () => {
    const boxes = html('- [x] done\n- [ ] open\n\n<input type="checkbox">').querySelectorAll('input')

    expect([...boxes].map(box => [box.checked, box.disabled])).toEqual([[true, true], [false, true], [false, true]])
  })

  it('loads relative images through the API', () => {
    const view = html('![a](img/a.png)\n\n<img src="../b.png">')

    expect([...view.querySelectorAll('img')].map(image => image.getAttribute('src')))
      .toEqual(['/api/asset?path=docs%2Fimg%2Fa.png', '/api/asset?path=b.png'])
  })

  it('highlights known code and keeps its text', () => {
    const view = html('```js\nconst a = "<b>"\n```\n\n```nothing\n<i>\n```')

    expect(view.querySelector('.language-js .hljs-keyword').textContent).toBe('const')
    expect(view.querySelector('.language-js').textContent).toBe('const a = "<b>"\n')
    expect(view.querySelector('.language-nothing').children).toHaveLength(0)
  })

  it('keeps column alignment and lets wide tables scroll', () => {
    const view = html('| a |\n|--:|\n| 1 |')

    expect(view.querySelector('.tableWrapper > table td[align="right"]')).not.toBeNull()
  })

  it('gives headings distinct prefixed anchors', () => {
    const ids = [...html('# Set up!\n\n## Set up\n\n<h2 id="app">x</h2>').querySelectorAll('[id]')].map(e => e.id)

    expect(ids).toEqual(['user-content-set-up', 'user-content-set-up-1', 'user-content-x'])
  })
})

describe('links in the view', () => {
  it.each([
    ['b.md', { type: 'document', path: 'docs/b.md' }],
    ['../README.md#x', { type: 'document', path: 'README.md' }],
    ['#set-up', { type: 'anchor', id: 'user-content-set-up' }],
    ['https://x.test', { type: 'external' }],
    ['mailto:a@x.test', { type: 'external' }],
    ['javascript:alert(1)', { type: 'none' }],
    ['../../outside.md', { type: 'none' }],
    ['script.sh', { type: 'none' }],
    ['flow.mmd', { type: 'document', path: 'docs/flow.mmd' }],
    ['../s.plantuml', { type: 'document', path: 's.plantuml' }],
    ['', { type: 'none' }],
  ])('%s', (href, expected) => {
    expect(followLink('docs/a.md', href)).toEqual(expected)
  })
})
