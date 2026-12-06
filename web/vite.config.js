import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import vuetify from 'vite-plugin-vuetify'
import { filterThemes } from './plantuml-themes.js'

const dir = path => fileURLToPath(new URL(path, import.meta.url))

// The PlantUML engine is shipped as it is, being large and prebuilt, and fetches
// its companion files by name at run time. Only some of its themes go along.
function plantuml() {
  const resolve = createRequire(import.meta.url).resolve
  const files = ['plantuml.js', 'viz-global.js', 'themes.js', 'emoji.js', 'openiconic.js']

  const read = (file) => {
    const content = readFileSync(resolve(`@plantuml/core/${file}`))

    return file === 'themes.js' ? filterThemes(content.toString('utf8')).code : content
  }

  return {
    name: 'mdtap-plantuml',
    generateBundle() {
      for (const file of files) {
        this.emitFile({
          type: 'asset',
          // Never under "vendor": "go install" leaves such folders out.
          fileName: `engines/plantuml/${file}`,
          source: read(file),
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
    // draw.html is the page "mdtap --build" draws the site's diagrams with.
    rollupOptions: {
      input: { main: dir('./index.html'), draw: dir('./draw.html') },
    },
  },
  test: {
    environment: 'jsdom',
  },
})
