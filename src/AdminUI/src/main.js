import { createApp } from 'vue'
import { createVuetify } from 'vuetify'
import 'vuetify/styles'
import '@mdi/font/css/materialdesignicons.css'
import App from './App.vue'
import router from './router'
import { setupI18n } from './i18n'

const vuetify = createVuetify({
  theme: {
    defaultTheme: 'dark',
    themes: {
      light: {
        dark: false,
        colors: {
          background: '#F3F6FA',
          surface: '#FFFFFF',
          'on-surface': '#142338',
          'on-background': '#142338',
          primary: '#006D86',
          secondary: '#496377',
          accent: '#006D86',
          error: '#FF5252',
          info: '#2196F3',
          success: '#4CAF50',
          warning: '#FFC107',
        },
      },
      dark: {
        dark: true,
        colors: {
          background: '#0B121D',
          surface: '#131E2D',
          'on-surface': '#EFF5FC',
          'on-background': '#EFF5FC',
          'surface-bright': '#253649',
          'surface-light': '#213044',
          primary: '#56D9EA',
          'on-primary': '#062530',
          secondary: '#9FB3CA',
          accent: '#56D9EA',
          error: '#FF5252',
          info: '#2196F3',
          success: '#4CAF50',
          warning: '#FFC107',
        },
      },
    },
  },
})

const initApp = async () => {
  const i18n = await setupI18n()
  const app = createApp(App)

  app.use(vuetify)
  app.use(router)
  app.use(i18n)

  app.mount('#app')
}

initApp()
