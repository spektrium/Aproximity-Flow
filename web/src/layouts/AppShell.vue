<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import ToastHost from '../components/ToastHost.vue'
import { usePreferencesStore } from '../stores/preferences'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const preferences = usePreferencesStore()
const session = useSessionStore()
const { theme, locale, sidebar } = storeToRefs(preferences)
const { user, bootstrapRequired } = storeToRefs(session)
const loggingOut = ref(false)
const open = ref<Record<string, boolean>>({ workspace: true, cicd: true, infrastructure: true, administration: true })

const bare = computed(() => route.name === 'login' || route.name === 'setup')

const groups = computed(() => {
  const admin = user.value?.platform_role === 'admin'
  return [
    {
      id: 'workspace',
      label: t('shell.groups.workspace'),
      items: [
        { to: '/', label: t('shell.items.overview'), disabled: false },
        { to: '/projects', label: t('nav.projects'), disabled: !user.value },
        { to: '', label: t('shell.items.activity'), disabled: true },
      ],
    },
    {
      id: 'cicd',
      label: t('shell.groups.cicd'),
      items: [
        { to: '/pipelines', label: t('nav.pipelines'), disabled: !user.value },
        { to: '/configuration', label: t('nav.configuration'), disabled: !user.value },
        { to: '', label: t('shell.items.jobs'), disabled: true },
        { to: '', label: t('shell.items.schedules'), disabled: true },
        { to: '/artifacts', label: t('shell.items.artifacts'), disabled: !user.value },
      ],
    },
    {
      id: 'infrastructure',
      label: t('shell.groups.infrastructure'),
      items: [
        { to: '/runners', label: t('nav.runners'), disabled: !user.value },
        { to: '/runners/new', label: t('shell.items.newRunner'), disabled: !user.value },
        { to: '', label: t('shell.items.queue'), disabled: true },
        { to: '', label: t('shell.items.environments'), disabled: true },
      ],
    },
    {
      id: 'administration',
      label: t('shell.groups.administration'),
      items: [
        { to: '/admin/integrations', label: t('nav.integrations'), disabled: !user.value },
        { to: '/organizations', label: t('nav.organizations'), disabled: !user.value },
        { to: '/admin/users', label: t('nav.users'), disabled: !admin },
        { to: '', label: t('shell.items.audit'), disabled: true },
        { to: '/profile', label: t('nav.profile'), disabled: !user.value },
      ],
    },
  ]
})

function active(to: string) {
  if (!to) return false
  if (route.path === to) return true
  if (to === '/' || to === '/runners' || to === '/admin/integrations' || to === '/pipelines') {
    return to === '/pipelines' && route.path.startsWith('/pipelines/')
  }
  return route.path.startsWith(`${to}/`)
}

function focusContent(event: MouseEvent) {
  event.preventDefault()
  document.getElementById('content')?.focus()
}

async function logout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    await session.logout()
    await router.push('/login')
  } finally {
    loggingOut.value = false
  }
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
        <span
          class="brand-mark"
          aria-hidden="true"
        >A</span>
        <span v-if="sidebar === 'open' || bare">{{ t('shell.name') }}</span>
      </RouterLink>
      <div class="header-actions">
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
        <RouterLink
          v-if="user"
          class="nav-link"
          to="/profile"
        >
          {{ user.display_name }}
        </RouterLink>
        <button
          v-if="user"
          type="button"
          class="btn"
          data-variant="ghost"
          :disabled="loggingOut"
          @click="logout"
        >
          {{ t('nav.logout') }}
        </button>
        <RouterLink
          v-else
          to="/login"
        >
          {{ t('nav.login') }}
        </RouterLink>
        <RouterLink
          v-if="!user && bootstrapRequired"
          to="/setup"
        >
          {{ t('nav.setup') }}
        </RouterLink>
      </div>
    </header>
    <aside
      v-if="!bare"
      class="sidebar"
    >
      <nav :aria-label="t('shell.workspace')">
        <section
          v-for="group in groups"
          :key="group.id"
        >
          <button
            type="button"
            class="nav-group"
            :aria-expanded="open[group.id]"
            @click="open[group.id] = !open[group.id]"
          >
            <span>{{ group.label }}</span>
          </button>
          <div
            v-show="open[group.id] || sidebar === 'collapsed'"
            class="nav-items"
          >
            <template
              v-for="item in group.items"
              :key="item.label"
            >
              <RouterLink
                v-if="item.to && !item.disabled"
                class="nav-link"
                :to="item.to"
                :aria-current="active(item.to) ? 'page' : undefined"
              >
                <span class="nav-text">{{ item.label }}</span>
              </RouterLink>
              <button
                v-else
                type="button"
                class="nav-link"
                disabled
                :title="t('shell.soon')"
              >
                <span class="nav-text">{{ item.label }}</span>
              </button>
            </template>
          </div>
        </section>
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
      <div class="main-pad">
        <slot />
      </div>
    </main>
  </div>
  <ToastHost />
</template>
