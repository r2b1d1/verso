// Listens to the server's stream of changes made to files outside verso.
//
// One stream per page, closed when the page has been hidden for a long while
// so that a forgotten tab costs the server nothing; coming back opens it again, and
// every (re)connection starts with a "ready" event, on which the caller looks
// at everything once, so nothing missed in between stays missed.
const closed = 2 // EventSource.CLOSED

function parse(data) {
  try {
    const value = JSON.parse(data)
    if (value === null || typeof value !== 'object')
      return null

    return {
      mode: typeof value.mode === 'string' ? value.mode : '',
      all: value.all === true,
      paths: Array.isArray(value.paths) ? value.paths.filter(path => typeof path === 'string') : [],
    }
  }
  catch {
    return null
  }
}

export function useChanges({
  onReady,
  onChange,
  open = url => new EventSource(url),
  idleAfter = 30 * 60_000, // hidden for this long closes the stream; until then the tab can tell what changed
  retryAfter = 5_000, // a stream the browser gave up on is tried again after this
  hidden = () => document.visibilityState === 'hidden',
}) {
  let source = null
  let idle = null
  let retry = null
  let running = false

  function connect() {
    if (!running || source || hidden())
      return
    const mine = open('/api/changes')
    source = mine
    mine.addEventListener('ready', (event) => {
      const info = parse(event.data)
      if (info)
        onReady(info)
    })
    mine.addEventListener('change', (event) => {
      const info = parse(event.data)
      if (info)
        onChange(info)
    })
    mine.addEventListener('error', () => {
      // While it is connecting the browser retries by itself; a closed one it does not (sign-in lost, server away).
      if (mine.readyState !== closed)
        return
      mine.close()
      if (source === mine)
        source = null
      clearTimeout(retry)
      retry = setTimeout(connect, retryAfter)
    })
  }

  function disconnect() {
    clearTimeout(retry)
    source?.close()
    source = null
  }

  function onVisibility() {
    clearTimeout(idle)
    if (hidden())
      idle = setTimeout(disconnect, idleAfter)
    else
      connect()
  }

  function start() {
    if (running)
      return
    running = true
    document.addEventListener('visibilitychange', onVisibility)
    connect()
  }

  function stop() {
    running = false
    document.removeEventListener('visibilitychange', onVisibility)
    clearTimeout(idle)
    disconnect()
  }

  // Opens the stream again, such as after signing in.
  function restart() {
    disconnect()
    connect()
  }

  return { start, stop, restart }
}
