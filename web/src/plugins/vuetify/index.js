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

export default createVuetify({
  defaults,
  icons,
  theme: { defaultTheme: preferredTheme(), themes },
})
