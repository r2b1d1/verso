import { describe, expect, it } from 'vitest'
import { diagramFileKind, foldersAbove, folderOf, isDocument, newFilePath } from '@/editor/files'

describe('file names', () => {
  it.each([
    ['ideas', 'ideas.md'],
    [' notes/ideas.md ', 'notes/ideas.md'],
    ['/top', 'top.md'],
    ['UPPER.MD', 'UPPER.MD'],
    ['v1.2', 'v1.2.md'],
    ['d/flow.mmd', 'd/flow.mmd'],
    ['seq.PUML', 'seq.PUML'],
    ['notes.uml', 'notes.uml.md'],
    ['', ''],
    ['notes/', ''],
    [null, ''],
  ])('completes %j', (typed, path) => {
    expect(newFilePath(typed)).toBe(path)
  })

  it.each([
    ['a.mmd', 'mermaid'], ['a/b.MERMAID', 'mermaid'], ['a.puml', 'plantuml'], ['a.plantuml', 'plantuml'],
    ['a.md', null], ['mmd', null], ['a.constructor', null], ['', null], [null, null],
  ])('diagram kind of %j', (path, kind) => {
    expect(diagramFileKind(path)).toBe(kind)
  })

  it('knows its documents', () => {
    expect(['a.md', 'a.mmd', 'a.puml'].every(isDocument)).toBe(true)
    expect(['a.txt', 'a.svg', 'md', ''].some(isDocument)).toBe(false)
  })

  it('finds the folders of a path', () => {
    expect(folderOf('a.md')).toBe('')
    expect(folderOf('a/b/c.md')).toBe('a/b/')
    expect(foldersAbove('a/b/c.md')).toEqual(['a', 'a/b'])
    expect(foldersAbove('')).toEqual([])
  })
})
