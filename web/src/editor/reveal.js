import { idPrefix } from '@/editor/render'

// showHeading scrolls to the heading named anchor, also one that is still to be
// drawn: it waits for it that long. Returns a function that ends the waiting.
export function showHeading(anchor, wait = 10000) {
  const find = () => {
    const heading = document.getElementById(idPrefix + anchor)
    heading?.scrollIntoView()

    return !!heading
  }
  if (find())
    return () => {}

  const observer = new MutationObserver(() => {
    if (find())
      stop()
  })
  const timer = setTimeout(() => observer.disconnect(), wait)
  function stop() {
    clearTimeout(timer)
    observer.disconnect()
  }
  observer.observe(document.body, { childList: true, subtree: true })

  return stop
}
