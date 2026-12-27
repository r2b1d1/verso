import { describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { useComments } from '@/composables/useComments'
import { addCommentButtons, showCommentCounts } from '@/editor/commentButtons'
import { renderMarkdown } from '@/editor/render'

const settle = async () => {
  for (let i = 0; i < 5; i++)
    await nextTick()
}

describe('heading buttons', () => {
  it('name their heading and say how many comments it has', () => {
    const root = document.createElement('div')
    root.append(renderMarkdown('# Plan\n\n## Risks & costs\n\ntext', 'a.md'))
    const onClick = vi.fn()

    addCommentButtons(root, onClick)
    showCommentCounts(root, { plan: 2 })
    const [plan, risks] = root.querySelectorAll('.comment-heading')

    expect(plan.getAttribute('aria-label')).toBe('Comment on this heading (2 open)')
    expect(risks.getAttribute('aria-label')).toBe('Comment on this heading')
    risks.click()
    expect(onClick).toHaveBeenCalledWith({ heading: 'risks--costs', title: 'Risks & costs' })
  })
})

describe('comments of the open file', () => {
  it('follow the file and count per heading', async () => {
    const api = {
      getComments: vi.fn(async () => ({ enabled: true, comments: [{ id: '1', path: 'a.md', heading: 'x' }, { id: '2', path: 'a.md', heading: 'x' }, { id: '3', path: 'a.md' }, { id: '4', path: 'b.md' }] })),
      resolveComment: vi.fn(async () => {}),
    }
    const path = ref('')
    const comments = useComments(api, () => path.value, () => {})

    path.value = 'a.md'
    await settle()
    expect(comments.counts.value).toEqual({ x: 2 })
    await comments.resolve('1')
    expect(api.resolveComment).toHaveBeenCalledWith('1')
    path.value = 'b.md'
    await settle()
    expect(comments.list.value.map(c => c.id)).toEqual(['4'])
    expect(comments.all.value).toHaveLength(4)
  })
})
