import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import vuetify from 'vite-plugin-vuetify'

const dir = path => fileURLToPath(new URL(path, import.meta.url))

// The PlantUML engine is shipped untouched: it is large, prebuilt, and fetches
// its companion files by name at run time.
function plantuml() {
  const resolve = createRequire(import.meta.url).resolve
  const files = ['plantuml.js', 'viz-global.js', 'themes.js', 'emoji.js', 'openiconic.js']

  return {
    name: 'mdtap-plantuml',
    generateBundle() {
      for (const file of files) {
        this.emitFile({
          type: 'asset',
          // Never under "vendor": "go install" leaves such folders out.
          fileName: `engines/plantuml/${file}`,
          source: readFileSync(resolve(`@plantuml/core/${file}`)),
        })
      }
    },
  }
}

export default defineConfig({
  plugins: [
    plantuml(),
    vue(),
    vuetify({ styles: { configFile: 'src/assets/styles/variables/_vuetify.scss' } }),
  ],
  resolve: {
    alias: {
      '@configured-variables': dir('./src/assets/styles/variables/_template.scss'),
      '@core': dir('./src/@core'),
      '@layouts': dir('./src/@layouts'),
      '@styles': dir('./src/assets/styles'),
      '@': dir('./src'),
    },
  },
  css: {
    preprocessorOptions: {
      scss: { api: 'modern-compiler' },
    },
  },
  build: {
    chunkSizeWarningLimit: 2000,
  },
  test: {
    environment: 'jsdom',
  },
})
