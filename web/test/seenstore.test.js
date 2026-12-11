import { afterEach, describe, expect, it, vi } from 'vitest'
import { seenStore } from '@/composables/seenStore'

const answer = (status, body) => ({ status, ok: status < 400, json: async () => body })

describe('versions marked as seen, kept by verso', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('asks verso for the version of a path', async () => {
    const fetch = vi.fn(async () => answer(200, { version: 'abc' }))
    vi.stubGlobal('fetch', fetch)
    expect(await seenStore.get('docs/a b.md')).toBe('abc')
    expect(fetch).toHaveBeenCalledWith('/api/seen?path=docs%2Fa+b.md', expect.objectContaining({ method: 'GET' }))
  })

  it('tells verso, as the page does for any change', async () => {
    const fetch = vi.fn(async () => answer(204))
    vi.stubGlobal('fetch', fetch)
    await seenStore.set('a.md', 'abc')
    const [url, options] = fetch.mock.calls[0]
    expect(url).toBe('/api/seen')
    expect(options.method).toBe('PUT')
    expect(options.headers['X-Verso']).toBe('1')
    expect(JSON.parse(options.body)).toEqual({ path: 'a.md', version: 'abc' })
  })

  it('stays quiet when verso cannot answer', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => answer(401, { error: 'unauthorized' })))
    expect(await seenStore.get('a.md')).toBe('')
    await expect(seenStore.set('a.md', 'abc')).resolves.toBeUndefined()
    vi.stubGlobal('fetch', vi.fn(async () => { throw new Error('offline') }))
    expect(await seenStore.get('a.md')).toBe('')
    await expect(seenStore.set('a.md', 'abc')).resolves.toBeUndefined()
  })

  it('does not use the browser storage', async () => {
    const before = localStorage.length + sessionStorage.length
    vi.stubGlobal('fetch', vi.fn(async () => answer(204)))
    await seenStore.set('a.md', 'abc')
    expect(localStorage.length + sessionStorage.length).toBe(before)
  })
})
