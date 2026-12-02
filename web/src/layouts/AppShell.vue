<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import ToastHost from '../components/ToastHost.vue'
import { usePreferencesStore } from '../stores/preferences'

export interface ShellItem {
  to: string
  label: string
  group?: string
}

const props = defineProps<{ items: ShellItem[]; bare?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const preferences = usePreferencesStore()
const { theme, locale, sidebar } = storeToRefs(preferences)

const groups = computed(() => {
  const order: string[] = []
  const grouped = new Map<string, ShellItem[]>()
  for (const item of props.items) {
    const name = item.group ?? ''
    if (!grouped.has(name)) {
      grouped.set(name, [])
      order.push(name)
    }
    grouped.get(name)?.push(item)
  }
  return order.map((name) => ({ name, items: grouped.get(name) ?? [] }))
})

function active(to: string) {
  if (to === '/') return route.path === '/'
  return route.path === to || route.path.startsWith(`${to}/`)
}

function focusContent(event: MouseEvent) {
  event.preventDefault()
  document.getElementById('content')?.focus()
}
</script>

<template>
  <a
    class="skip"
    href="#content"
    @click="focusContent"
  >{{ t('shell.skip') }}</a>
  <div
    class="shell"
    :data-sidebar="sidebar"
    :data-bare="bare ? 'true' : 'false'"
  >
    <header class="header">
      <RouterLink
        class="brand"
        to="/"
      >
        {{ t('shell.name') }}
      </RouterLink>
      <div class="header-actions">
        <slot name="tools" />
        <div
          class="segmented"
          role="group"
          :aria-label="t('language.label')"
        >
          <button
            type="button"
            :aria-pressed="locale === 'en'"
            @click="preferences.setLocale('en')"
          >
            {{ t('language.en') }}
          </button>
          <button
            type="button"
            :aria-pressed="locale === 'ru'"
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
    <aside
      v-if="!bare"
      class="sidebar"
    >
      <nav :aria-label="t('shell.workspace')">
        <div
          v-for="group in groups"
          :key="group.name || 'root'"
        >
          <p
            v-if="group.name && sidebar === 'open'"
            class="nav-label"
          >
            {{ group.name }}
          </p>
          <RouterLink
            v-for="item in group.items"
            :key="item.to"
            class="nav-link"
            :to="item.to"
            :aria-current="active(item.to) ? 'page' : undefined"
            :aria-label="item.label"
          >
            <span
              class="nav-mark"
              aria-hidden="true"
            >{{ item.label.slice(0, 1) }}</span>
            <span
              v-if="sidebar === 'open'"
              class="nav-text"
              aria-hidden="true"
            >{{ item.label }}</span>
          </RouterLink>
        </div>
      </nav>
      <button
        type="button"
        class="nav-toggle"
        :aria-expanded="sidebar === 'open'"
        @click="preferences.toggleSidebar()"
      >
        {{ sidebar === 'open' ? t('shell.collapse') : t('shell.expand') }}
      </button>
    </aside>
    <main
      id="content"
      class="shell-main"
      tabindex="-1"
    >
      <slot name="banner" />
      <div class="main-pad">
        <slot />
      </div>
    </main>
  </div>
  <ToastHost />
</template>
