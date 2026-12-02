<script setup lang="ts">
import { watch } from 'vue'
import { RouterLink, RouterView } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from './stores/preferences'

const { t, locale } = useI18n()
const preferences = usePreferencesStore()
const { theme, locale: selectedLocale } = storeToRefs(preferences)

watch(selectedLocale, (value) => {
  locale.value = value
}, { immediate: true })

watch(locale, () => {
  document.title = t('shell.name')
}, { immediate: true })
</script>

<template>
  <a
    class="skip"
    href="#content"
  >{{ t('shell.skip') }}</a>
  <header class="header">
    <RouterLink
      class="brand"
      to="/"
    >{{ t('shell.name') }}</RouterLink>
    <div class="header-actions">
      <div
        class="segmented"
        role="group"
        :aria-label="t('language.label')"
      >
        <button
          type="button"
          :aria-pressed="selectedLocale === 'en'"
          @click="preferences.setLocale('en')"
        >
          {{ t('language.en') }}
        </button>
        <button
          type="button"
          :aria-pressed="selectedLocale === 'ru'"
          @click="preferences.setLocale('ru')"
        >
          {{ t('language.ru') }}
        </button>
      </div>
      <div
        class="segmented"
        role="group"
        :aria-label="t('theme.label')"
      >
        <button
          type="button"
          :aria-pressed="theme === 'light'"
          @click="preferences.setTheme('light')"
        >
          {{ t('theme.light') }}
        </button>
        <button
          type="button"
          :aria-pressed="theme === 'dark'"
          @click="preferences.setTheme('dark')"
        >
          {{ t('theme.dark') }}
        </button>
      </div>
    </div>
  </header>
  <main
    id="content"
    class="content"
    tabindex="-1"
  >
    <RouterView />
  </main>
</template>
