import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import vuetify from 'vite-plugin-vuetify'

const dir = path => fileURLToPath(new URL(path, import.meta.url))

export default defineConfig({
  plugins: [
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
