import { Editor } from '@tiptap/core'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { withCopyButton } from '@/editor/copy'
import { createExtensions } from '@/editor/extensions'

describe('copying code', () => {
  const writeText = vi.fn(async () => {})

  beforeEach(() => {
    vi.useFakeTimers()
    writeText.mockClear()
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
  })
  afterEach(() => {
    vi.useRealTimers()
    delete navigator.clipboard
  })

  const click = async button => {
    button.click()
    await vi.advanceTimersByTimeAsync(0)
  }

  it('wraps the block in its place, and copies it without the last line break', async () => {
    const holder = document.createElement('div')
    holder.innerHTML = '<p></p><pre><code>ls -a\n\n</code></pre><p></p>'
    const block = holder.querySelector('pre')
    const wrapper = withCopyButton(block, () => block.textContent)
    const button = wrapper.querySelector('button')

    expect(holder.children[1]).toBe(wrapper)
    expect(button.getAttribute('aria-label')).toBe('Copy code')
    await click(button)
    expect(writeText).toHaveBeenCalledWith('ls -a\n')
    expect(button.title).toBe('Copied')
    await vi.advanceTimersByTimeAsync(2000)
    expect(button.title).toBe('Copy code')
  })

  it('says when it cannot copy', async () => {
    writeText.mockRejectedValueOnce(new Error('denied'))
    const button = withCopyButton(document.createElement('pre'), () => 'x').querySelector('button')

    await click(button)
    expect(button.title).toContain('Cannot copy')
  })

  it.each(['js', 'mermaid', ''])('copies the current text of a "%s" block in the editor, leaving the file alone', async language => {
    const body = `\`\`\`${language}\nfirst\n\`\`\``
    const editor = new Editor({ extensions: createExtensions('a.md', { previews: true }), content: body, contentType: 'markdown' })

    editor.commands.insertContentAt(1, 'my ')
    await click(editor.view.dom.querySelector('.copy-code'))
    expect(writeText).toHaveBeenCalledWith('my first')
    expect(editor.getMarkdown()).toBe(body.replace('first', 'my first'))
    editor.destroy()
  })
})
