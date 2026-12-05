import { createVuetify } from 'vuetify'
import defaults from './defaults'
import { icons } from './icons'
import { themes } from './theme'

// Styles
import '@core/scss/template/libs/vuetify/index.scss'
import 'vuetify/styles'
import './icons.css'

const key = 'mdtap-theme'

function preferredTheme() {
  try {
    const stored = localStorage.getItem(key)
    if (stored === 'light' || stored === 'dark')
      return stored
  }
  catch { /* storage can be blocked; fall back to the system setting */ }

  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function rememberTheme(name) {
  try {
    localStorage.setItem(key, name)
  }
  catch { /* only a convenience */ }
}

// The layout styles expect the breakpoints of Vuetify 3 (1280 pixels is "lg"); Vuetify 4 lowered them.
export const breakpoints = { xs: 0, sm: 600, md: 960, lg: 1280, xl: 1920, xxl: 2560 }

export default createVuetify({
  display: { thresholds: breakpoints },
  defaults,
  icons,
  theme: { defaultTheme: preferredTheme(), themes },
})
