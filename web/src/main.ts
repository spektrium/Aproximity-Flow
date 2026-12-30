import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { i18n } from './i18n'
import { createAppRouter } from './router'
import './styles/main.css'

const app = createApp(App)
app.use(createPinia())
app.use(i18n)
app.use(createAppRouter())
app.mount('#app')

// A tab can retain the old entry point across an upgrade. Retry a missing
// dynamic chunk once per build and tab, only when the server has a new entry.
window.addEventListener('vite:preloadError', () => {
  const entry = document.querySelector<HTMLScriptElement>('script[type=module][src]')?.getAttribute('src')
  if (!entry || !navigator.onLine) return
  void fetch('/', { cache: 'no-cache' }).then(async response => {
    if (!response.ok || !response.headers.get('content-type')?.includes('text/html')) return
    const index = new DOMParser().parseFromString(await response.text(), 'text/html')
    const next = index.querySelector('script[type=module][src]')?.getAttribute('src')
    if (!next || next === entry || sessionStorage.getItem('aflow.reloaded') === entry) return
    sessionStorage.setItem('aflow.reloaded', entry)
    location.reload()
  }).catch(() => { /* Keep the current page during a network outage. */ })
})
