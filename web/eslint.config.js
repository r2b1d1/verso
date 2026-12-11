// The checks of "npm run lint": ESLint's recommended rules and the recommended rules of Vue 3.
import js from '@eslint/js'
import globals from 'globals'
import pluginVue from 'eslint-plugin-vue'

export default [
  { ignores: ['dist/**', 'node_modules/**'] },
  js.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    languageOptions: {
      ecmaVersion: 'latest',
      sourceType: 'module',
      globals: { ...globals.browser },
    },
  },
  // Whitespace inside some elements is part of what is shown (the lines of a diff), so the
  // formatting rule that adds line breaks inside elements stays off.
  { rules: { 'vue/multiline-html-element-content-newline': 'off' } },
  // The build scripts and the config files run in Node.js, the tests in Node.js with a DOM.
  {
    files: ['*.mjs', '*.js', 'test/**/*.js'],
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
  },
]
