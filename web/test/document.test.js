import { describe, expect, it, vi } from 'vitest'
import { useDocument } from '@/composables/useDocument'

function setup(content) {
  const api = {
    getFile: vi.fn(async path => ({ path, content, version: 'v1' })),
    saveFile: vi.fn(async (path, text) => ({ path, content: `${text.replace(/\n*$/, '')}\n`, version: 'v2' })),
    deleteFile: vi.fn(async () => null),
  }

  return { api, ...useDocument(api) }
}

// Stands in for the mounted rich editor.
function editorReturning(state, markdown) {
  const commit = vi.fn(() => { state.richDirty = false })

  return { commit, snapshot: () => ({ markdown, commit }) }
}

describe('document', () => {
  it('never rewrites an unedited file', async () => {
    const d = setup('* keeps   its style\n')
    await d.open('a.md')

    expect(d.doc.editing).toBe(false)
    d.edit()
    expect(d.doc.mode).toBe('rich')
    expect(d.dirty.value).toBe(false)
    expect(await d.save()).toBe(false)
    d.toSource()
    expect(d.doc.draft).toBe('* keeps   its style\n')
    expect(d.dirty.value).toBe(false)
    expect(d.api.saveFile).not.toHaveBeenCalled()
  })

  it('opens a lossy file as source, and rich only when forced', async () => {
    const d = setup('<!-- note -->\n')
    await d.open('a.md')
    d.edit()

    expect(d.doc.mode).toBe('source')
    expect(d.doc.loss).not.toBeNull()
    expect(d.toRich()).toBe(false)
    expect(d.doc.mode).toBe('source')
    expect(d.toRich({ force: true })).toBe(true)
    expect(d.doc.mode).toBe('rich')
    expect(d.dirty.value).toBe(false)
  })

  it('puts the frontmatter back when saving rich text', async () => {
    const d = setup('---\na: 1\n---\n\nold\n')
    await d.open('a.md')
    d.edit()
    d.richEditor.value = editorReturning(d.doc, 'new')
    d.doc.richDirty = true

    expect(await d.save()).toBe(true)
    expect(d.api.saveFile).toHaveBeenCalledWith('a.md', '---\na: 1\n---\n\nnew', 'v1')
    expect(d.richEditor.value.commit).toHaveBeenCalled()
    expect(d.dirty.value).toBe(false)
    expect(d.doc.version).toBe('v2')
  })

  it('keeps source edits unsaved across a switch to rich text', async () => {
    const d = setup('old\n')
    await d.open('a.md')
    d.toSource()
    d.doc.draft = 'new\n'
    d.toRich()

    expect(d.dirty.value).toBe(true)
    await d.save()
    expect(d.api.saveFile).toHaveBeenCalledWith('a.md', 'new\n', 'v1')
    expect(d.dirty.value).toBe(false)
  })

  it('keeps what is typed while a save is running', async () => {
    const d = setup('<!-- c -->\n')
    await d.open('a.md')
    d.doc.draft = 'first'
    const saving = d.save()
    d.doc.draft = 'second'
    await saving

    expect(d.doc.draft).toBe('second')
    expect(d.dirty.value).toBe(true)
  })

  it('stays unsaved after a conflict, and overwrites with the latest version', async () => {
    const d = setup('<!-- c -->\n')
    await d.open('a.md')
    d.doc.draft = 'mine\n'
    d.api.saveFile.mockRejectedValueOnce(new Error('conflict'))

    await expect(d.save()).rejects.toThrow('conflict')
    expect(d.dirty.value).toBe(true)
    expect(d.doc.saving).toBe(false)

    d.api.getFile.mockResolvedValueOnce({ path: 'a.md', content: 'theirs\n', version: 'v9' })
    await d.overwrite()
    expect(d.api.saveFile).toHaveBeenLastCalledWith('a.md', 'mine\n', 'v9')
  })

  it('keeps unsaved rich edits in the view, and saves them from there', async () => {
    const d = setup('---\na: 1\n---\n\nold\n')
    await d.open('a.md')
    d.edit()
    d.richEditor.value = editorReturning(d.doc, 'new')
    d.doc.richDirty = true
    d.view()

    expect(d.doc.editing).toBe(false)
    expect(d.doc.draft).toBe('---\na: 1\n---\n\nnew')
    expect(d.dirty.value).toBe(true)
    d.edit()
    expect(d.doc.mode).toBe('rich')
    expect(d.dirty.value).toBe(true)
    d.view()
    await d.save()
    expect(d.api.saveFile).toHaveBeenCalledWith('a.md', '---\na: 1\n---\n\nnew', 'v1')
    expect(d.dirty.value).toBe(false)
  })

  it('opens every file in the view, also after editing another', async () => {
    const d = setup('x\n')
    await d.open('a.md')
    d.edit()
    await d.open('b.md')

    expect(d.doc.editing).toBe(false)
    expect(d.dirty.value).toBe(false)
  })

  it('deletes the open file with the version it read, and closes it', async () => {
    const d = setup('x\n')
    expect(await d.remove()).toBe(false)
    await d.open('a.md')
    d.edit()

    expect(await d.remove()).toBe(true)
    expect(d.api.deleteFile).toHaveBeenCalledWith('a.md', 'v1')
    expect(d.doc.path).toBe('')
    expect(d.doc.editing).toBe(false)
    expect(d.dirty.value).toBe(false)
  })

  it('keeps the file open when deleting fails', async () => {
    const d = setup('x\n')
    await d.open('a.md')
    d.api.deleteFile.mockRejectedValueOnce(new Error('conflict'))

    await expect(d.remove()).rejects.toThrow('conflict')
    expect(d.doc.path).toBe('a.md')
    expect(d.doc.saving).toBe(false)
  })

  it('edits a diagram file as source only', async () => {
    const d = setup('a -> b\n')
    await d.open('flow.puml')
    d.edit()

    expect(d.doc.editing).toBe(true)
    expect(d.doc.mode).toBe('source')
    expect(d.doc.loss).toBeNull()
    expect(d.toRich({ force: true })).toBe(false)
  })

  it('ignores a slow open that was overtaken', async () => {
    const d = setup('x\n')
    let release
    d.api.getFile.mockImplementationOnce(() => new Promise(resolve => { release = resolve }))
    const slow = d.open('slow.md')
    await d.open('fast.md')
    release({ path: 'slow.md', content: 'slow\n', version: 'v1' })
    await slow

    expect(d.doc.path).toBe('fast.md')
  })
})
