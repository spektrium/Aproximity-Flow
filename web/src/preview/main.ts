import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { messages } from './i18n'
import PreviewApp from './PreviewApp.vue'
import { previewBuildMarker } from './marker'
import { createPreviewRouter } from './router'
import '../styles/main.css'

const i18n = createI18n({ legacy: false, locale: 'en', fallbackLocale: 'en', messages })
const app = createApp(PreviewApp)
app.use(createPinia())
app.use(i18n)
app.use(createPreviewRouter())
app.provide('previewBuildMarker', previewBuildMarker)
app.mount('#app')
