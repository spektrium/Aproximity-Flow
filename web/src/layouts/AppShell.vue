<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import AppIcon from '../components/AppIcon.vue'
import GlobalSearch from '../components/GlobalSearch.vue'
import ToastHost from '../components/ToastHost.vue'
import { useIdentityText } from '../composables/identityText'
import { usePreferencesStore } from '../stores/preferences'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

const props = defineProps<{ items?: { to: string; label: string; group: string }[]; bare?: boolean }>()
const preview = computed(() => Boolean(props.items))
const previewGroups = computed(() => [...new Set(props.items?.map(item => item.group))].map(group => ({
  group,
  items: props.items?.filter(item => item.group === group) ?? [],
})))

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const router = useRouter()
const preferences = usePreferencesStore()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const toasts = useToasts()
const { theme, locale, sidebar } = storeToRefs(preferences)
const { user, bootstrapRequired } = storeToRefs(session)
const loggingOut = ref(false)
const accountOpen = ref(false)
const mobileOpen = ref(false)
const mobileToggle = ref<HTMLButtonElement>()
const ciOpen = ref(localStorage.getItem('aflow.navigation.ci') !== 'closed')

const bare = computed(() => props.bare || route.name === 'login' || route.name === 'setup')
const pipelineActive = computed(() => route.path.startsWith('/pipelines') || route.path.startsWith('/jobs/'))
const ciActive = computed(() => pipelineActive.value || route.path === '/configuration')
const initials = computed(() => (user.value?.display_name || user.value?.username || '').trim().split(/\s+/).slice(0, 2).map(word => Array.from(word)[0]).join('').toUpperCase())
const links = computed(() => [
  { to: '/runners', label: t('nav.runners'), icon: 'runners' },
  { to: '/artifacts', label: t('shell.items.artifacts'), icon: 'box' },
  { to: '/admin/integrations', label: t('git.title'), icon: 'plug' },
  { to: '/organizations', label: t('nav.organizations'), icon: 'workspace' },
  ...(user.value?.platform_role === 'admin' ? [{ to: '/admin/users', label: t('nav.users'), icon: 'users' }] : []),
])
const searchPages = computed(() => [
  { to: '/', label: t('dashboard.title'), icon: 'dashboard' },
  { to: '/projects', label: t('nav.projects'), icon: 'folder' },
  { to: '/pipelines', label: t('nav.pipelines'), icon: 'pipeline' },
  { to: '/configuration', label: t('nav.configuration'), icon: 'code' },
  ...links.value,
])
const filters = ['all', 'running', 'failed', 'manual'] as const
const themes = ['light', 'dark', 'system'] as const
const locales = ['en', 'ru'] as const

watch(() => route.fullPath, () => {
  mobileOpen.value = false
  accountOpen.value = false
})
watch(ciOpen, open => localStorage.setItem('aflow.navigation.ci', open ? 'open' : 'closed'))

function active(to: string) {
  return route.path === to || (to !== '/' && route.path.startsWith(`${to}/`))
}

function focusContent(event: MouseEvent) {
  event.preventDefault()
  document.getElementById('content')?.focus()
}

function closeMobile() {
  mobileOpen.value = false
  mobileToggle.value?.focus()
}

async function logout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    const result = await session.logout()
    if (result.status === 204 || result.status === 401) await router.push('/login')
    else toasts.push('error', errorText('unknown'))
  } catch {
    toasts.push('error', errorText('network'))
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
    class="shell product-shell"
    :data-sidebar="sidebar"
    :data-bare="bare ? 'true' : 'false'"
    :data-mobile-open="mobileOpen"
    @keydown.esc="mobileOpen && closeMobile()"
  >
    <header class="header">
      <div class="brand-area">
        <button
          v-if="!bare"
          ref="mobileToggle"
          type="button"
          class="icon-button mobile-toggle"
          :aria-label="t('shell.workspace')"
          aria-controls="product-navigation"
          :aria-expanded="mobileOpen"
          @click="mobileOpen = !mobileOpen"
        >
          <AppIcon name="menu" />
        </button>
        <RouterLink
          class="brand"
          to="/"
          :aria-label="t('shell.name')"
        >
          <img
            src="/favicon.svg"
            width="27"
            height="27"
            alt=""
          >
          <span>{{ t('shell.name') }}</span>
        </RouterLink>
      </div>
      <div class="header-actions">
        <slot name="tools" />
        <template v-if="user && !bare">
          <GlobalSearch :pages="searchPages" />
          <RouterLink
            class="icon-button"
            to="/system"
            :aria-label="t('status.title')"
            :title="t('status.title')"
          >
            <AppIcon
              name="help"
              :size="18"
            />
          </RouterLink>
          <PopoverRoot v-model:open="accountOpen">
            <PopoverTrigger
              class="avatar account-toggle"
              :aria-label="t('nav.account')"
              :title="user.display_name"
            >
              {{ initials }}
            </PopoverTrigger>
            <PopoverPortal>
              <PopoverContent
                class="account-panel"
                align="end"
                :side-offset="10"
                :aria-label="t('nav.account')"
              >
                <RouterLink
                  class="account-identity"
                  to="/profile"
                >
                  <strong>{{ user.display_name }}</strong>
                  <span>{{ user.email }}</span>
                </RouterLink>
                <div class="account-options">
                  <span>{{ t('language.label') }}</span>
                  <div
                    class="segmented"
                    role="group"
                    :aria-label="t('language.label')"
                  >
                    <button
                      v-for="name in locales"
                      :key="name"
                      type="button"
                      :aria-pressed="locale === name"
                      @click="preferences.setLocale(name)"
                    >
                      {{ t(`language.${name}`) }}
                    </button>
                  </div>
                </div>
                <div class="account-options">
                  <span>{{ t('theme.label') }}</span>
                  <div
                    class="segmented"
                    role="group"
                    :aria-label="t('theme.label')"
                  >
                    <button
                      v-for="name in themes"
                      :key="name"
                      type="button"
                      :aria-pressed="theme === name"
                      @click="preferences.setTheme(name)"
                    >
                      {{ t(`theme.${name}`) }}
                    </button>
                  </div>
                </div>
                <button
                  type="button"
                  class="btn account-logout"
                  data-variant="secondary"
                  :disabled="loggingOut"
                  @click="logout"
                >
                  {{ t('nav.logout') }}
                </button>
              </PopoverContent>
            </PopoverPortal>
          </PopoverRoot>
        </template>
        <template v-else>
          <div
            class="segmented"
            role="group"
            :aria-label="t('language.label')"
          >
            <button
              v-for="name in locales"
              :key="name"
              type="button"
              :aria-pressed="locale === name"
              @click="preferences.setLocale(name)"
            >
              {{ t(`language.${name}`) }}
            </button>
          </div>
          <div
            class="segmented"
            role="group"
            :aria-label="t('theme.label')"
          >
            <button
              v-for="name in themes"
              :key="name"
              type="button"
              :aria-pressed="theme === name"
              @click="preferences.setTheme(name)"
            >
              {{ t(`theme.${name}`) }}
            </button>
          </div>
          <RouterLink
            v-if="!preview && !bare && !user"
            class="btn"
            data-variant="secondary"
            :to="bootstrapRequired ? '/setup' : '/login'"
          >
            {{ bootstrapRequired ? t('nav.setup') : t('nav.login') }}
          </RouterLink>
        </template>
      </div>
    </header>
    <button
      v-if="mobileOpen"
      class="sidebar-backdrop"
      type="button"
      :aria-label="t('shell.close')"
      tabindex="-1"
      @click="closeMobile"
    />
    <aside
      v-if="!bare"
      id="product-navigation"
      class="sidebar"
    >
      <nav
        class="product-nav"
        :aria-label="t('shell.workspace')"
      >
        <template v-if="preview">
          <section
            v-for="group in previewGroups"
            :key="group.group"
          >
            <h2 class="nav-label">
              {{ group.group }}
            </h2>
            <RouterLink
              v-for="item in group.items"
              :key="item.to"
              class="nav-link"
              :to="item.to"
              :title="item.label"
              :aria-label="item.label"
              :aria-current="active(item.to) ? 'page' : undefined"
            >
              <AppIcon
                name="chevron"
                :size="13"
              /><span class="nav-text">{{ item.label }}</span>
            </RouterLink>
          </section>
        </template>
        <template v-else>
          <div
            v-if="workspace.organizations.length"
            class="workspace-picker"
          >
            <AppIcon name="workspace" />
            <select
              :aria-label="t('shell.workspace')"
              :title="workspace.organization?.name"
              :value="workspace.selected"
              @change="workspace.select(($event.target as HTMLSelectElement).value)"
            >
              <option
                v-for="item in workspace.organizations"
                :key="item.id"
                :value="item.id"
              >
                {{ item.name }}
              </option>
            </select>
            <AppIcon
              name="down"
              :size="13"
            />
          </div>
          <RouterLink
            class="nav-link"
            to="/"
            :aria-current="active('/') ? 'page' : undefined"
            :title="t('dashboard.title')"
            :aria-label="t('dashboard.title')"
          >
            <AppIcon name="dashboard" /><span class="nav-text">{{ t('dashboard.title') }}</span>
          </RouterLink>
          <template v-if="user">
            <RouterLink
              class="nav-link"
              to="/projects"
              :aria-current="active('/projects') ? 'page' : undefined"
              :title="t('nav.projects')"
              :aria-label="t('nav.projects')"
            >
              <AppIcon name="folder" /><span class="nav-text">{{ t('nav.projects') }}</span>
            </RouterLink>
            <div
              class="ci-navigation"
              :data-active="ciActive"
            >
              <button
                type="button"
                class="nav-link ci-toggle"
                :aria-label="t('shell.groups.cicd')"
                :aria-expanded="ciOpen"
                @click="ciOpen = !ciOpen"
              >
                <AppIcon name="pipeline" /><span>{{ t('shell.groups.cicd') }}</span><AppIcon
                  name="down"
                  :size="13"
                />
              </button>
              <div
                v-show="ciOpen"
                class="ci-children"
              >
                <RouterLink
                  class="nav-link"
                  to="/pipelines"
                  :aria-current="pipelineActive ? 'page' : undefined"
                  :title="t('nav.pipelines')"
                  :aria-label="t('nav.pipelines')"
                >
                  <AppIcon name="pipeline" /><span class="nav-text">{{ t('nav.pipelines') }}</span>
                </RouterLink>
                <div
                  v-if="pipelineActive && sidebar === 'open'"
                  class="pipeline-filters"
                >
                  <RouterLink
                    v-for="filter in filters"
                    :key="filter"
                    :to="{ name: 'pipelines', query: { project: typeof route.query.project === 'string' ? route.query.project : undefined, status: filter === 'all' ? undefined : filter } }"
                    :aria-current="route.name === 'pipelines' && (route.query.status || 'all') === filter ? 'page' : undefined"
                  >
                    {{ t(`dashboard.filters.${filter}`) }}
                  </RouterLink>
                </div>
                <RouterLink
                  class="nav-link"
                  to="/configuration"
                  :aria-current="active('/configuration') ? 'page' : undefined"
                  :title="t('nav.configuration')"
                  :aria-label="t('nav.configuration')"
                >
                  <AppIcon name="code" /><span class="nav-text">{{ t('nav.configuration') }}</span>
                </RouterLink>
                <span
                  class="nav-link nav-unavailable"
                  :title="t('shell.soon')"
                  aria-disabled="true"
                >
                  <AppIcon name="calendar" /><span class="nav-text">{{ t('shell.items.schedules') }}</span>
                </span>
              </div>
            </div>
            <RouterLink
              v-for="link in links"
              :key="link.to"
              class="nav-link"
              :to="link.to"
              :aria-current="active(link.to) ? 'page' : undefined"
              :title="link.label"
              :aria-label="link.label"
            >
              <AppIcon :name="link.icon" /><span class="nav-text">{{ link.label }}</span>
            </RouterLink>
          </template>
        </template>
      </nav>
      <div class="sidebar-footer">
        <RouterLink
          v-if="user"
          class="nav-link"
          to="/profile"
          :aria-current="active('/profile') ? 'page' : undefined"
          :title="t('nav.profile')"
          :aria-label="t('nav.profile')"
        >
          <AppIcon name="settings" /><span class="nav-text">{{ t('nav.profile') }}</span>
        </RouterLink>
        <div class="sidebar-account">
          <div
            v-if="user"
            class="sidebar-identity"
          >
            <span
              class="avatar"
              aria-hidden="true"
            >{{ initials }}</span>
            <span class="nav-text"><strong>{{ user.display_name }}</strong><small>{{ user.email }}</small></span>
          </div>
          <button
            type="button"
            class="icon-button desktop-toggle"
            :aria-expanded="sidebar === 'open'"
            :aria-label="sidebar === 'open' ? t('shell.collapse') : t('shell.expand')"
            :title="sidebar === 'open' ? t('shell.collapse') : t('shell.expand')"
            @click="preferences.toggleSidebar()"
          >
            <AppIcon :name="sidebar === 'open' ? 'left' : 'chevron'" />
          </button>
        </div>
      </div>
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
