import { defineStore } from 'pinia'
import { onScopeDispose, ref, watch } from 'vue'

export type ThemeName = 'light' | 'dark' | 'system'
export type LocaleName = 'en' | 'ru'

const themeKey = 'aflow.theme'
const localeKey = 'aflow.locale'
const sidebarKey = 'aflow.sidebar'

function readTheme(): ThemeName {
  const stored = localStorage.getItem(themeKey)
  return stored === 'light' || stored === 'dark' ? stored : 'system'
}

function readLocale(): LocaleName {
  const stored = localStorage.getItem(localeKey)
  if (stored === 'en' || stored === 'ru') return stored
  return navigator.language.toLowerCase().startsWith('ru') ? 'ru' : 'en'
}

export const usePreferencesStore = defineStore('preferences', () => {
  const theme = ref<ThemeName>(readTheme())
  const locale = ref<LocaleName>(readLocale())
  const sidebar = ref<'open' | 'collapsed'>(localStorage.getItem(sidebarKey) === 'collapsed' ? 'collapsed' : 'open')

  const systemTheme = typeof window.matchMedia === 'function' ? window.matchMedia('(prefers-color-scheme: dark)') : null

  function applyTheme() {
    document.documentElement.dataset.theme = theme.value === 'system' ? (systemTheme?.matches ? 'dark' : 'light') : theme.value
  }

  systemTheme?.addEventListener('change', applyTheme)
  onScopeDispose(() => systemTheme?.removeEventListener('change', applyTheme))

  function apply() {
    applyTheme()
    document.documentElement.lang = locale.value
    localStorage.setItem(themeKey, theme.value)
    localStorage.setItem(localeKey, locale.value)
  }

  function setTheme(next: ThemeName) {
    theme.value = next
  }

  function setLocale(next: LocaleName) {
    locale.value = next
  }

  function toggleSidebar() {
    sidebar.value = sidebar.value === 'open' ? 'collapsed' : 'open'
    localStorage.setItem(sidebarKey, sidebar.value)
  }

  watch([theme, locale], apply, { immediate: true })

  return { theme, locale, sidebar, setTheme, setLocale, toggleSidebar }
})
