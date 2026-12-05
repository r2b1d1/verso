// Colors are Vuetify's default light and dark themes. Only the values that the
// admin template's component styles read, and Vuetify does not define, are here.
const shadows = (xs, sm, md, lg, xl) => ({
  'shadow-key-umbra-color': '#000000',
  'shadow-xs-opacity': xs,
  'shadow-sm-opacity': sm,
  'shadow-md-opacity': md,
  'shadow-lg-opacity': lg,
  'shadow-xl-opacity': xl,
})

export const themes = {
  light: {
    // The file panel, set apart from the main window.
    colors: { panel: '#e2e2e2' },
    variables: {
      ...shadows(0.06, 0.08, 0.1, 0.14, 0.18),
      // Vuetify's default "surface-variant".
      'tooltip-background': '#424242',
    },
  },
  dark: {
    colors: { panel: '#2a2a2a' },
    variables: {
      ...shadows(0.18, 0.2, 0.22, 0.24, 0.26),
      'tooltip-background': '#a3a3a3',
    },
  },
}
