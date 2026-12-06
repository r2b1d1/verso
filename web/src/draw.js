// The page "mdtap --build" opens in a headless browser: it draws the diagrams
// of the saved site map that have no picture yet, saves each, and reports.
import { api } from '@/api'
import { drawSite } from '@/editor/site'

const state = document.getElementById('state')

async function draw() {
  const code = new URLSearchParams(window.location.hash.slice(1)).get('code') ?? ''
  window.history.replaceState(null, '', window.location.pathname)
  await api.signIn(code)
  const { diagrams } = await api.getSiteDiagrams()

  return drawSite(diagrams, {
    save: api.saveSiteDiagram,
    progress: (done, total) => { state.textContent = `Drawing diagrams: ${done} of ${total}` },
  })
}

draw()
  .then(report => api.reportDrawn(report))
  .catch(error => api.reportDrawn({ drawn: 0, failed: [], error: error?.data?.detail ?? error?.key ?? error?.message ?? String(error) }))
  .finally(() => { state.textContent = 'Done.' })
