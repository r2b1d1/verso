// Size of the file panel: a width in pixels, or a rail when folded completely.
// Pure helpers, so the rules can be tested without a browser.
export const defaultWidth = 260
export const minWidth = 180
export const railWidth = 56
// Dragging the edge below this folds the panel into the rail.
export const foldBelow = 120
const maxShare = 0.6
const maxPixels = 720

export function maxWidth(viewport) {
  return Math.max(minWidth, Math.min(maxPixels, Math.floor(viewport * maxShare)))
}

export function clampWidth(width, viewport) {
  if (!Number.isFinite(width))
    return defaultWidth

  return Math.round(Math.min(maxWidth(viewport), Math.max(minWidth, width)))
}

// Where the edge was dragged to: fold into the rail or set a width.
export function settle(edge, viewport) {
  if (!Number.isFinite(edge))
    return { railed: false, width: defaultWidth }

  return edge < foldBelow
    ? { railed: true, width: null }
    : { railed: false, width: clampWidth(edge, viewport) }
}

const key = 'mdtap-nav'

export function readSize(viewport) {
  try {
    const stored = JSON.parse(localStorage.getItem(key) ?? 'null')
    if (stored && typeof stored === 'object') {
      return {
        railed: stored.railed === true,
        width: clampWidth(Number(stored.width), viewport),
      }
    }
  }
  catch { /* storage can be blocked or hold anything; use the default */ }

  return { railed: false, width: defaultWidth }
}

export function writeSize({ railed, width }) {
  try {
    localStorage.setItem(key, JSON.stringify({ railed, width }))
  }
  catch { /* only a convenience */ }
}
