// The layer order must be declared before any other style.
import '@/assets/styles/reset.scss'
import { createApp } from 'vue'
import App from '@/App.vue'
import vuetify from '@/plugins/vuetify'

// Fonts are bundled so that nothing is fetched from the network.
import '@fontsource/public-sans/400.css'
import '@fontsource/public-sans/500.css'
import '@fontsource/public-sans/600.css'
import '@fontsource/public-sans/700.css'

// Styles
import '@core/scss/template/index.scss'
import '@layouts/styles/index.scss'
import '@/assets/styles/github.scss'
import '@/assets/styles/editor.scss'

createApp(App).use(vuetify).mount('#app')
