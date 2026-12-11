// Which files differ from the last commit: M modified, A added, ? not tracked,
// U in conflict, and which of those the user marked as seen. Asked of the server at most every few seconds, because git
// has to look at the whole folder; a failed or unknown answer shows nothing
// rather than marks that may be stale.
import { shallowRef } from 'vue'

export function useGitMarks(fetchStatus, { gap = 5000, now = () => Date.now() } = {}) {
  const marks = shallowRef({})
  const reviewed = shallowRef(new Set()) // marked files whose version on disk the user marked as seen
  let last = -Infinity
  let timer = null
  let running = false
  let again = false
  let generation = 0

  async function run() {
    last = now()
    running = true
    const mine = generation
    try {
      const answer = await fetchStatus()
      if (mine === generation)
        marks.value = answer?.unknown ? {} : answer?.files ?? {}
        reviewed.value = new Set(answer?.unknown ? [] : answer?.seen ?? [])
    }
    catch {
      if (mine === generation) {
        marks.value = {}
        reviewed.value = new Set()
      }
    }
    finally {
      running = false
      if (again) {
        again = false
        request()
      }
    }
  }

  // Asks for fresh marks: at once, or when the gap since the last ask is over; many asks make one.
  function request() {
    if (running) {
      again = true

      return
    }
    if (timer)
      return
    const wait = Math.max(0, last + gap - now())
    if (wait === 0) {
      run()
    }
    else {
      timer = setTimeout(() => {
        timer = null
        run()
      }, wait)
    }
  }

  // Shows no marks, and drops any answer still on its way.
  function clear() {
    generation++
    clearTimeout(timer)
    timer = null
    again = false
    marks.value = {}
    reviewed.value = new Set()
  }

  return { marks, reviewed, request, clear }
}
