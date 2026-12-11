// Makes the tab title blink when something changed while the page is hidden,
// so someone looking at another tab notices. It blinks for a while and then
// stays marked, because browsers slow the timers of background tabs; it goes
// back to the plain title when the page is shown again. No timer runs
// otherwise.
export function useTitleAlert({
  every = 1000,
  blinkFor = 30_000,
  label = '●',
  hidden = () => document.visibilityState === 'hidden',
  setTitle = (title) => { document.title = title },
  now = () => Date.now(),
} = {}) {
  let base = ''
  let timer = null
  let alerting = false
  let started = 0
  let lit = false
  let text = 'Updated'

  const marked = () => `${label} ${text} - ${base}`

  function show() {
    setTitle(alerting && lit ? marked() : base)
  }

  function tick() {
    if (now() - started >= blinkFor) {
      clearInterval(timer)
      timer = null
      lit = true // stays marked
    }
    else {
      lit = !lit
    }
    show()
  }

  // The title to show when nothing is going on.
  function setBase(title) {
    base = title
    show()
  }

  // Something changed: blink if nobody is looking. text says what, such as "plan.md changed";
  // while it blinks, a later call only changes the text.
  function alert(what = 'Updated') {
    if (!hidden())
      return
    text = what
    if (alerting) {
      show()

      return
    }
    alerting = true
    lit = true
    started = now()
    show()
    timer = setInterval(tick, every)
  }

  function calm() {
    clearInterval(timer)
    timer = null
    alerting = false
    lit = false
    show()
  }

  function onVisibility() {
    if (!hidden())
      calm()
  }

  document.addEventListener('visibilitychange', onVisibility)

  function stop() {
    document.removeEventListener('visibilitychange', onVisibility)
    calm()
  }

  return { setBase, alert, stop }
}
