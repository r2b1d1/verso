import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useGitMarks } from '@/composables/useGitMarks'

describe('marks of files that differ from the last commit', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  const make = (answer, options = {}) => {
    const fetchStatus = vi.fn(async () => answer)

    return { fetchStatus, ...useGitMarks(fetchStatus, { gap: 5000, now: () => Date.now(), ...options }) }
  }

  it('asks at once the first time and shows the answer', async () => {
    const g = make({ files: { 'a.md': 'M' } })
    g.request()
    await vi.advanceTimersByTimeAsync(0)
    expect(g.fetchStatus).toHaveBeenCalledTimes(1)
    expect(g.marks.value).toEqual({ 'a.md': 'M' })
  })

  it('knows which marked files were marked as seen', async () => {
    const g = make({ files: { 'a.md': 'M', 'b.md': 'M' }, seen: ['a.md'] })
    g.request()
    await vi.advanceTimersByTimeAsync(0)
    expect([...g.reviewed.value]).toEqual(['a.md'])
    g.clear()
    expect(g.reviewed.value.size).toBe(0)
  })

  it('makes many asks within the gap one later ask', async () => {
    const g = make({ files: {} })
    g.request()
    await vi.advanceTimersByTimeAsync(0)
    for (let i = 0; i < 20; i++)
      g.request()
    await vi.advanceTimersByTimeAsync(4000)
    expect(g.fetchStatus).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1100)
    expect(g.fetchStatus).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(20000)
    expect(g.fetchStatus).toHaveBeenCalledTimes(2)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('shows nothing when the answer is unknown or fails', async () => {
    const g = make({ files: { 'a.md': 'M' } })
    g.request()
    await vi.advanceTimersByTimeAsync(0)
    g.fetchStatus.mockResolvedValueOnce({ files: {}, unknown: true })
    g.request()
    await vi.advanceTimersByTimeAsync(5100)
    expect(g.marks.value).toEqual({})
    g.fetchStatus.mockResolvedValueOnce({ files: { 'b.md': 'A' } })
    g.request()
    await vi.advanceTimersByTimeAsync(5100)
    expect(g.marks.value).toEqual({ 'b.md': 'A' })
    g.fetchStatus.mockRejectedValueOnce(new Error('offline'))
    g.request()
    await vi.advanceTimersByTimeAsync(5100)
    expect(g.marks.value).toEqual({})
  })

  it('asks again after an answer that came while a change was reported', async () => {
    let release
    const g = make({ files: { 'a.md': 'M' } })
    g.fetchStatus.mockImplementationOnce(() => new Promise((resolve) => { release = resolve }))
    g.request()
    g.request()
    expect(g.fetchStatus).toHaveBeenCalledTimes(1)
    release({ files: {} })
    await vi.advanceTimersByTimeAsync(5100)
    expect(g.fetchStatus).toHaveBeenCalledTimes(2)
    expect(g.marks.value).toEqual({ 'a.md': 'M' })
  })

  it('clears, and ignores an answer still on its way', async () => {
    let release
    const g = make({ files: {} })
    g.fetchStatus.mockImplementationOnce(() => new Promise((resolve) => { release = resolve }))
    g.request()
    g.clear()
    release({ files: { 'a.md': 'M' } })
    await vi.advanceTimersByTimeAsync(0)
    expect(g.marks.value).toEqual({})
    expect(vi.getTimerCount()).toBe(0)
  })
})
