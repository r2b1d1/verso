// Which version of each file the user marked as seen. It is kept by verso, in
// its data folder on this machine, and not in the browser: a failure to read or
// write it is not an error, the changes are simply shown again.
import { api } from '@/api'

export const seenStore = {
  async get(path) {
    try {
      return (await api.getSeen(path)).version ?? ''
    }
    catch {
      return ''
    }
  },

  // The text of the version last seen, found in the history; null when it is not there.
  async base(path) {
    try {
      return (await api.getSeenBase(path)).content ?? null
    }
    catch {
      return null
    }
  },

  set(path, version) {
    return api.setSeen(path, version).catch(() => {})
  },
}
