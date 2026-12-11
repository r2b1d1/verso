import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useChanges } from '@/composables/useChanges'
import { useDocument } from '@/composables/useDocument'
import { countChanges } from '@/editor/delta'

// A stand-in for EventSource that a test can talk through.
class FakeSource {
  constructor(url) {
    this.url = url
    this.readyState = 1
    this.listeners = {}
    this.closedByUs = false
  }

  addEventListener(name, fn) {
    this.listeners[name] = fn
  }

  close() {
    this.readyState = 2
    this.closedByUs = true
  }

  send(name, data) {
    this.listeners[name]?.({ data: typeof data === 'string' ? data : JSON.stringify(data) })
  }

  fail(state) {
    this.readyState = state
    this.listeners.error?.({})
  }
}

describe('stream of changes', () => {
  let sources
  let hiddenNow
  const open = (url) => {
    const source = new FakeSource(url)
    sources.push(source)

    return source
  }
  const make = (extra = {}) => {
    const calls = { ready: [], change: [] }
    const changes = useChanges({
      onReady: info => calls.ready.push(info),
      onChange: info => calls.change.push(info),
      open,
      hidden: () => hiddenNow,
      idleAfter: 1000,
      retryAfter: 500,
      ...extra,
    })

    return { changes, calls }
  }

  beforeEach(() => {
    vi.useFakeTimers()
    sources = []
    hiddenNow = false
  })
  afterEach(() => vi.useRealTimers())

  it('opens one stream and passes on what it says', () => {
    const { changes, calls } = make()
    changes.start()
    changes.start()
    expect(sources).toHaveLength(1)
    expect(sources[0].url).toBe('/api/changes')
    sources[0].send('ready', { mode: 'watch' })
    sources[0].send('change', { paths: ['a.md', 7, 'b/c.md'] })
    sources[0].send('change', { all: true })
    expect(calls.ready).toEqual([{ mode: 'watch', all: false, paths: [] }])
    expect(calls.change).toEqual([{ mode: '', all: false, paths: ['a.md', 'b/c.md'] }, { mode: '', all: true, paths: [] }])
    changes.stop()
    expect(sources[0].closedByUs).toBe(true)
  })

  it('ignores what is not a report', () => {
    const { changes, calls } = make()
    changes.start()
    sources[0].send('change', 'not json')
    sources[0].send('change', 'null')
    sources[0].send('change', '5')
    expect(calls.change).toEqual([])
    changes.stop()
  })

  it('does not open while the page is hidden, and does when it shows', () => {
    hiddenNow = true
    const { changes } = make()
    changes.start()
    expect(sources).toHaveLength(0)
    hiddenNow = false
    document.dispatchEvent(new Event('visibilitychange'))
    expect(sources).toHaveLength(1)
    changes.stop()
  })

  it('closes after a while hidden and opens again on return', () => {
    const { changes } = make()
    changes.start()
    hiddenNow = true
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(900)
    expect(sources[0].closedByUs).toBe(false)
    vi.advanceTimersByTime(200)
    expect(sources[0].closedByUs).toBe(true)
    hiddenNow = false
    document.dispatchEvent(new Event('visibilitychange'))
    expect(sources).toHaveLength(2)
    changes.stop()
  })

  it('stays open when the page comes back before the wait is over', () => {
    const { changes } = make()
    changes.start()
    hiddenNow = true
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(500)
    hiddenNow = false
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(5000)
    expect(sources).toHaveLength(1)
    expect(sources[0].closedByUs).toBe(false)
    changes.stop()
  })

  it('leaves a reconnecting stream to the browser and retries a closed one', () => {
    const { changes } = make()
    changes.start()
    sources[0].fail(0)
    vi.advanceTimersByTime(5000)
    expect(sources).toHaveLength(1)
    sources[0].fail(2)
    vi.advanceTimersByTime(400)
    expect(sources).toHaveLength(1)
    vi.advanceTimersByTime(200)
    expect(sources).toHaveLength(2)
    changes.stop()
    vi.advanceTimersByTime(5000)
    expect(sources).toHaveLength(2)
  })

  it('restarts on request', () => {
    const { changes } = make()
    changes.start()
    changes.restart()
    expect(sources).toHaveLength(2)
    expect(sources[0].closedByUs).toBe(true)
    changes.stop()
  })
})

function setup(files) {
  const disk = { ...files }
  const version = path => `v:${disk[path]}`
  const api = {
    getFile: vi.fn(async (path) => {
      if (!(path in disk))
        throw Object.assign(new Error('not_found'), { key: 'not_found' })

      return { path, content: disk[path], version: version(path) }
    }),
    saveFile: vi.fn(async (path, text) => {
      disk[path] = text

      return { path, content: text, version: version(path) }
    }),
    deleteFile: vi.fn(),
  }

  return { api, disk, ...useDocument(api) }
}

describe('what changed since the user last looked', () => {
  it('loads a newer file at once and shows it against what was seen', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    expect(d.doc.seen).toBe('one\n')
    d.disk['a.md'] = 'one\ntwo\n'

    expect(await d.sync()).toBe('applied')
    expect(d.doc.saved).toBe('one\ntwo\n')
    expect(d.doc.draft).toBe('one\ntwo\n')
    expect(d.doc.seen).toBe('one\n')
    expect(d.onDisk.value).toBe('one\ntwo\n')
    expect(countChanges(d.doc.seen, d.onDisk.value)).toEqual({ added: 1, removed: 0 })
  })

  it('keeps showing against the first text through several changes, until marked seen', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.disk['a.md'] = 'one\ntwo\n'
    await d.sync()
    d.disk['a.md'] = 'zero\none\ntwo\n'
    await d.sync()
    expect(countChanges(d.doc.seen, d.onDisk.value)).toEqual({ added: 2, removed: 0 })
    d.markSeen()
    expect(d.doc.seen).toBe('zero\none\ntwo\n')
    expect(d.onDisk.value).toBe(d.doc.seen)
  })

  it('says nothing when the file is the same', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    expect(await d.sync()).toBe('same')
    expect(d.api.getFile).toHaveBeenCalledTimes(2)
  })

  it('never drops unsaved changes: the newer file is held back', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.doc.draft = 'one\nmine\n'
    d.disk['a.md'] = 'one\ntheirs\n'

    expect(await d.sync()).toBe('held')
    expect(d.doc.draft).toBe('one\nmine\n')
    expect(d.doc.saved).toBe('one\n')
    expect(d.doc.disk.content).toBe('one\ntheirs\n')
    expect(d.onDisk.value).toBe('one\ntheirs\n')
  })

  it('remembers a refusal for that version only', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.doc.draft = 'mine\n'
    d.disk['a.md'] = 'theirs\n'
    await d.sync()
    d.keepMine()
    expect(d.doc.declined).toBe(d.doc.disk.version)
    await d.sync()
    expect(d.doc.declined).toBe(d.doc.disk.version)
    d.disk['a.md'] = 'theirs, again\n'
    await d.sync()
    expect(d.doc.disk.content).toBe('theirs, again\n')
    expect(d.doc.declined).not.toBe(d.doc.disk.version)
    expect(d.doc.draft).toBe('mine\n')
  })

  it('loads the held file when asked, and the baseline stays', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.doc.draft = 'mine\n'
    d.disk['a.md'] = 'theirs\n'
    await d.sync()
    d.acceptDisk()
    expect(d.doc.draft).toBe('theirs\n')
    expect(d.doc.saved).toBe('theirs\n')
    expect(d.doc.disk).toBeNull()
    expect(d.dirty.value).toBe(false)
    expect(d.doc.seen).toBe('one\n')
  })

  it('counts what the user saves as seen', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.doc.draft = 'one\nmine\n'
    await d.save()
    expect(d.doc.seen).toBe('one\nmine\n')
    expect(await d.sync()).toBe('same')
  })

  it('rebuilds the rich editor from the newer file', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.edit()
    const revision = d.doc.revision
    d.disk['a.md'] = 'one\n\ntwo\n'

    expect(await d.sync()).toBe('applied')
    expect(d.doc.mode).toBe('rich')
    expect(d.doc.richBase).toBe('one\n\ntwo\n')
    expect(d.doc.revision).toBe(revision + 1)
    expect(d.dirty.value).toBe(false)
  })

  it('does not put a file the rich editor would damage into it', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    d.edit()
    d.disk['a.md'] = '<!-- note -->\n\none\n'

    expect(await d.sync()).toBe('applied')
    expect(d.doc.mode).toBe('source')
    expect(d.doc.loss).not.toBeNull()
    expect(d.doc.draft).toBe('<!-- note -->\n\none\n')
    expect(d.dirty.value).toBe(false)
  })

  it('reports a file deleted on disk', async () => {
    const d = setup({ 'a.md': 'one\n' })
    await d.open('a.md')
    delete d.disk['a.md']
    expect(await d.sync()).toBe('gone')
  })

  it('does not apply an answer for a file that is no longer open', async () => {
    const d = setup({ 'a.md': 'one\n', 'b.md': 'bee\n' })
    await d.open('a.md')
    d.disk['a.md'] = 'one\ntwo\n'
    let release
    d.api.getFile.mockImplementationOnce(async (path) => {
      await new Promise((resolve) => { release = resolve })

      return { path, content: d.disk[path], version: `v:${d.disk[path]}` }
    })
    const pending = d.sync()
    await d.open('b.md')
    release()
    expect(await pending).toBe('same')
    expect(d.doc.path).toBe('b.md')
    expect(d.doc.saved).toBe('bee\n')
  })

  it('does not mark a file too long to compare', () => {
    const long = `${'line\n'.repeat(15000)}`
    expect(countChanges(long, `${long}x\n`)).toBeNull()
  })
})

describe('a file already changed when it is opened', () => {
  const store = () => {
    const kept = new Map()

    return { kept, get: path => kept.get(path) ?? '', set: (path, version) => kept.set(path, version) }
  }
  const make = (files, committed, seen = store()) => {
    const disk = { ...files }
    const api = {
      getFile: vi.fn(async path => ({ path, content: disk[path], version: `v:${disk[path]}` })),
      saveFile: vi.fn(async (path, text) => {
        disk[path] = text

        return { path, content: text, version: `v:${text}` }
      }),
    }
    const head = vi.fn(async path => committed[path] ?? null)

    return { api, disk, head, seen, ...useDocument(api, { seen, head }) }
  }

  it('is shown against the last commit', async () => {
    const d = make({ 'a.md': 'one\ntwo\n' }, { 'a.md': 'one\n' })
    await d.open('a.md')
    expect(d.doc.seen).toBe('one\n')
    expect(d.doc.seenFrom).toBe('commit')
    expect(countChanges(d.doc.seen, d.onDisk.value)).toEqual({ added: 1, removed: 0 })
  })

  it('is not compared when it is the same as the last commit', async () => {
    const d = make({ 'a.md': 'one\n' }, { 'a.md': 'one\n' })
    await d.open('a.md')
    expect(d.doc.seen).toBe('one\n')
    expect(d.doc.seenFrom).toBe('seen')
  })

  it('keeps the text it was opened with when git does not know the file', async () => {
    const d = make({ 'new.md': 'fresh\n' }, {})
    await d.open('new.md')
    expect(d.doc.seen).toBe('fresh\n')
    expect(d.doc.seenFrom).toBe('seen')
  })

  it('does not ask git for a version it was marked as seen', async () => {
    const seen = store()
    const d = make({ 'a.md': 'one\ntwo\n' }, { 'a.md': 'one\n' }, seen)
    seen.set('a.md', 'v:one\ntwo\n')
    await d.open('a.md')
    expect(d.head).not.toHaveBeenCalled()
    expect(d.doc.seen).toBe('one\ntwo\n')
  })

  it('remembers what was marked as seen, until the file changes again', async () => {
    const seen = store()
    const first = make({ 'a.md': 'one\ntwo\n' }, { 'a.md': 'one\n' }, seen)
    await first.open('a.md')
    first.markSeen()
    expect(first.doc.seenFrom).toBe('seen')
    expect(seen.get('a.md')).toBe('v:one\ntwo\n')

    const again = make({ 'a.md': 'one\ntwo\n' }, { 'a.md': 'one\n' }, seen)
    await again.open('a.md')
    expect(again.doc.seen).toBe('one\ntwo\n')

    const changed = make({ 'a.md': 'one\ntwo\nthree\n' }, { 'a.md': 'one\n' }, seen)
    await changed.open('a.md')
    expect(changed.doc.seen).toBe('one\n')
    expect(changed.doc.seenFrom).toBe('commit')
  })

  it('counts its own save as seen, and remembers it', async () => {
    const seen = store()
    const d = make({ 'a.md': 'one\ntwo\n' }, { 'a.md': 'one\n' }, seen)
    await d.open('a.md')
    d.doc.draft = 'one\ntwo\nmine\n'
    await d.save()
    expect(d.doc.seen).toBe('one\ntwo\nmine\n')
    expect(d.doc.seenFrom).toBe('seen')
    expect(seen.get('a.md')).toBe('v:one\ntwo\nmine\n')
  })

  it('opens the file even if asking git fails', async () => {
    const d = make({ 'a.md': 'one\n' }, {})
    d.head.mockRejectedValueOnce(new Error('git is gone'))
    await d.open('a.md')
    expect(d.doc.path).toBe('a.md')
    expect(d.doc.seen).toBe('one\n')
  })

  it('does not apply an answer for a file that is no longer open', async () => {
    const d = make({ 'a.md': 'one\ntwo\n', 'b.md': 'bee\n' }, { 'a.md': 'one\n' })
    let release
    d.head.mockImplementationOnce(() => new Promise((resolve) => { release = resolve }))
    const opening = d.open('a.md')
    await vi.waitFor(() => expect(release).toBeTypeOf('function'))
    await d.open('b.md')
    release('one\n')
    await opening
    expect(d.doc.path).toBe('b.md')
    expect(d.doc.seen).toBe('bee\n')
  })
})

describe('a file changed and committed since the user saw it', () => {
  const make = (disk, remembered, base) => {
    const seen = {
      get: vi.fn(async () => remembered),
      base: vi.fn(async () => base),
      set: vi.fn(),
    }
    const api = { getFile: vi.fn(async path => ({ path, content: disk, version: `v:${disk}` })) }
    const head = vi.fn(async () => disk) // committed: the same as the file

    return { seen, ...useDocument(api, { seen, head }) }
  }

  it('is compared with the version the user saw, found in the history', async () => {
    const d = make('new\n', 'v:old\n', 'old\n')
    await d.open('a.md')
    expect(d.doc.seen).toBe('old\n')
    expect(d.doc.seenFrom).toBe('seen')
    expect(d.seen.set).not.toHaveBeenCalled()
  })

  it('falls back on the last commit when that version is not in the history', async () => {
    const d = make('new\n', 'v:old\n', null)
    await d.open('a.md')
    expect(d.doc.seen).toBe('new\n') // the last commit is the same: nothing to compare
    expect(d.doc.seenFrom).toBe('seen')
    expect(d.seen.set).toHaveBeenCalledWith('a.md', 'v:new\n')
  })

  it('records a file with nothing to compare as seen, once', async () => {
    const d = make('same\n', '', null)
    await d.open('a.md')
    expect(d.seen.set).toHaveBeenCalledTimes(1)
    expect(d.seen.set).toHaveBeenCalledWith('a.md', 'v:same\n')
    expect(d.seen.base).not.toHaveBeenCalled()
  })

  it('does nothing when the version is the one marked as seen', async () => {
    const d = make('same\n', 'v:same\n', null)
    await d.open('a.md')
    expect(d.seen.set).not.toHaveBeenCalled()
    expect(d.seen.base).not.toHaveBeenCalled()
  })
})
