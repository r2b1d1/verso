// Which files and folders are being modified on disk right now, for the file
// list. A path counts as busy for a few seconds after its last change; the
// folders above it are busy as long as it is, even when they are folded.
import { shallowRef } from 'vue'
import { foldersAbove } from '@/editor/files'

// More files than this at once (a checkout, a generator) mark folders only.
const manyFiles = 100
// What is kept at most, so a flood cannot grow the table without bound.
const maxKept = 2000

export function useActivity({ ttl = 4000, now = () => Date.now() } = {}) {
  const busy = shallowRef(new Set())
  const until = new Map() // path -> when it stops being busy
  let timer = null

  function publish() {
    busy.value = new Set(until.keys())
  }

  function schedule() {
    clearTimeout(timer)
    timer = null
    if (!until.size)
      return
    const next = Math.min(...until.values())
    timer = setTimeout(expire, Math.max(0, next - now()) + 1)
  }

  function expire() {
    const t = now()
    for (const [path, end] of until) {
      if (end <= t)
        until.delete(path)
    }
    publish()
    schedule()
  }

  // Marks changed paths busy. skip is a path shown live already, which needs no sign.
  function note(paths, skip = '') {
    const end = now() + ttl
    const files = paths.length > manyFiles ? [] : paths
    for (const path of paths) {
      if (path === skip)
        continue
      for (const folder of foldersAbove(path))
        until.set(folder, end)
    }
    for (const path of files) {
      if (path !== skip && (until.size < maxKept || until.has(path)))
        until.set(path, end)
    }
    publish()
    schedule()
  }

  // A file that was opened is followed live, so it is not busy any more.
  function forget(path) {
    if (until.delete(path)) {
      publish()
      schedule()
    }
  }

  function stop() {
    clearTimeout(timer)
    timer = null
    until.clear()
    publish()
  }

  return { busy, note, forget, stop }
}
