import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useActivity } from '@/composables/useActivity'

describe('activity in the file list', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  const make = () => useActivity({ ttl: 1000 })

  it('marks a file and the folders above it, then lets go', () => {
    const a = make()
    a.note(['docs/deep/x.md'])
    expect([...a.busy.value].sort()).toEqual(['docs', 'docs/deep', 'docs/deep/x.md'])
    vi.advanceTimersByTime(900)
    expect(a.busy.value.size).toBe(3)
    vi.advanceTimersByTime(200)
    expect(a.busy.value.size).toBe(0)
  })

  it('keeps a path busy while changes keep coming', () => {
    const a = make()
    a.note(['x.md'])
    vi.advanceTimersByTime(800)
    a.note(['x.md'])
    vi.advanceTimersByTime(800)
    expect(a.busy.value.has('x.md')).toBe(true)
    vi.advanceTimersByTime(300)
    expect(a.busy.value.has('x.md')).toBe(false)
  })

  it('does not mark the file shown live', () => {
    const a = make()
    a.note(['open.md', 'other.md'], 'open.md')
    expect([...a.busy.value]).toEqual(['other.md'])
    a.note(['d/open.md'], 'd/open.md')
    expect(a.busy.value.has('d')).toBe(false)
  })

  it('marks folders only when very many files change at once', () => {
    const a = make()
    a.note(Array.from({ length: 500 }, (_, i) => `gen/f${i}.md`))
    expect([...a.busy.value]).toEqual(['gen'])
  })

  it('forgets a path when it is opened', () => {
    const a = make()
    a.note(['x.md'])
    a.forget('x.md')
    expect(a.busy.value.size).toBe(0)
  })

  it('stops its timer and clears when stopped', () => {
    const a = make()
    a.note(['x.md'])
    a.stop()
    expect(a.busy.value.size).toBe(0)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('runs no timer when nothing is busy', () => {
    const a = make()
    expect(vi.getTimerCount()).toBe(0)
    a.note(['x.md'])
    expect(vi.getTimerCount()).toBe(1)
    vi.advanceTimersByTime(2000)
    expect(vi.getTimerCount()).toBe(0)
  })
})
