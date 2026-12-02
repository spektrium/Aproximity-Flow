import { defineStore } from 'pinia'
import { ref, watch } from 'vue'

export type ThemeName = 'light' | 'dark'
export type LocaleName = 'en' | 'ru'

const themeKey = 'aflow.theme'
const localeKey = 'aflow.locale'

function readTheme(): ThemeName {
  const stored = localStorage.getItem(themeKey)
  if (stored === 'light' || stored === 'dark') return stored
  if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
    return 'dark'
  }
  return 'light'
}

function readLocale(): LocaleName {
  const stored = localStorage.getItem(localeKey)
  if (stored === 'en' || stored === 'ru') return stored
  return navigator.language.toLowerCase().startsWith('ru') ? 'ru' : 'en'
}

export const usePreferencesStore = defineStore('preferences', () => {
  const theme = ref<ThemeName>(readTheme())
  const locale = ref<LocaleName>(readLocale())

  function apply() {
    document.documentElement.dataset.theme = theme.value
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

  watch([theme, locale], apply, { immediate: true })

  return { theme, locale, setTheme, setLocale }
})
