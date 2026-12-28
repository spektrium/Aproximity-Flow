<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import AppIcon from '../components/AppIcon.vue'
import AppSelect from '../components/AppSelect.vue'
import GlobalSearch from '../components/GlobalSearch.vue'
import SidebarNavigation from '../components/SidebarNavigation.vue'
import { shellProject } from '../composables/shell'
import { canManage, listProjects, type Project } from '../api/identity'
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
async function switchWorkspace(id: string) {
  const destination = route.name === 'organization' || route.name === 'access'
    ? '/organizations/' + id + (route.name === 'access' ? '/access' : '')
    : route.name === 'pipelines' ? '/pipelines'
    : projectContext.value || route.query.project || route.path.startsWith('/projects/') ? '/' : ''
  if (destination && destination !== route.fullPath && await router.push(destination)) return
  workspace.select(id)
}
const projectContext = ref<Project>()
provide(shellProject, projectContext)

const bare = computed(() => props.bare || route.name === 'login' || route.name === 'setup')
const initials = computed(() => (user.value?.display_name || user.value?.username || '').trim().split(/\s+/).slice(0, 2).map(word => Array.from(word)[0]).join('').toUpperCase())
const teamProjects = ref<Project[]>([])
const teamOrgs = computed(() => {
  const ids = new Set(workspace.organizations.filter(org => canManage(org.role)).map(org => org.id))
  for (const project of teamProjects.value) {
    if (project.permissions?.includes('group.manage')) ids.add(project.organization_id)
  }
  return workspace.organizations.filter(org => ids.has(org.id))
})
watch(() => [session.user?.id, workspace.projectsRevision] as const, async ([userID]) => {
  teamProjects.value = []
  if (!userID) return
  try {
    const response = await listProjects()
    if (session.user?.id === userID && response.status === 200 && Array.isArray(response.body?.items)) teamProjects.value = response.body.items
  } catch {
    // Search stays usable without the delegated-team shortcut.
  }
}, { immediate: true })
const searchPages = computed(() => [
  { to: '/', label: t('dashboard.title'), icon: 'dashboard' },
  { to: '/projects', label: t('nav.projects'), icon: 'folder' },
  { to: '/pipelines', label: t('ux05.runs'), icon: 'pipeline' },
  { to: '/modules', label: t('polish.modules.title'), icon: 'layers' },
  { to: '/pipelines?attention=1', label: t('ux05.attention'), icon: 'clock' },
  ...(teamOrgs.value.length ? [{ to: teamOrgs.value.length === 1 ? '/organizations/' + teamOrgs.value[0].id : '/organizations', label: t('ux05.teams'), icon: 'users' }] : []),
  ...(session.can('platform.admin.access') ? [{ to: '/admin', label: t('access.admin'), icon: 'health' }] : []),
])
const themes = ['light', 'dark', 'system'] as const
const locales = ['en', 'ru'] as const

watch(() => route.fullPath, async () => {
  const fromMobile = mobileOpen.value
  mobileOpen.value = false
  accountOpen.value = false
  if (fromMobile) {
    await nextTick()
    document.getElementById('content')?.focus()
  }
})

watch([() => route.params.id, () => workspace.ready, () => route.name], ([id, ready, name]) => {
  if (ready && typeof id === 'string' && (name === 'organization' || name === 'access')) workspace.select(id)
}, { immediate: true })

function active(to: string) {
  return route.path === to || (to !== '/' && route.path.startsWith(`${to}/`))
}

function focusContent(event: MouseEvent) {
  event.preventDefault()
  document.getElementById('content')?.focus()
}

async function toggleMobile() {
  if (mobileOpen.value) {
    closeMobile()
    return
  }
  mobileOpen.value = true
  await nextTick()
  document.querySelector<HTMLElement>('#product-navigation :is(select, a[href], button)')?.focus()
}

const desktop = window.matchMedia?.('(min-width: 769px)')
function resetMobile(event: MediaQueryListEvent) {
  if (event.matches) mobileOpen.value = false
}
onMounted(() => desktop?.addEventListener('change', resetMobile))
onUnmounted(() => desktop?.removeEventListener('change', resetMobile))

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
          @click="toggleMobile"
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
            v-if="session.can('platform.admin.access')"
            class="area-link"
            :to="route.path.startsWith('/admin') ? '/' : '/admin'"
          >
            {{ t(route.path.startsWith('/admin') ? 'access.return' : 'access.admin') }}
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
                :inert="!accountOpen"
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
            v-if="route.path.startsWith('/admin') && workspace.multiple"
            class="workspace-picker"
          >
            <AppIcon name="workspace" />
            <AppSelect
              :model-value="workspace.selected"
              :label="t('ux05.adminOrganization')"
              :options="[
                { value: '', label: t('ux05.chooseOrganization') },
                ...workspace.organizations.map(item => ({ value: item.id, label: item.name })),
              ]"
              @update:model-value="switchWorkspace"
            />
          </div>
          <SidebarNavigation
            v-if="user"
            :project="projectContext"
            :compact="sidebar === 'collapsed' && !mobileOpen"
            @expand="preferences.toggleSidebar()"
          />
          <RouterLink
            v-else
            class="nav-link"
            to="/"
            :aria-current="active('/') ? 'page' : undefined"
          >
            <AppIcon name="dashboard" /><span class="nav-text">{{ t('dashboard.title') }}</span>
          </RouterLink>
        </template>
      </nav>
      <div class="sidebar-footer">
        <div class="sidebar-account">
          <RouterLink
            v-if="user"
            to="/profile"
            class="sidebar-identity"
            :title="t('nav.profile')"
            :aria-label="t('nav.profile')"
            :aria-current="active('/profile') ? 'page' : undefined"
          >
            <span
              class="avatar"
              aria-hidden="true"
            >{{ initials }}</span>
            <span class="nav-text"><strong>{{ user.display_name }}</strong><small>{{ user.email }}</small></span>
          </RouterLink>
          <button
            type="button"
            class="icon-button desktop-toggle"
            :aria-expanded="sidebar === 'open'"
            :aria-label="sidebar === 'open' ? t('shell.collapse') : t('shell.expand')"
            :title="sidebar === 'open' ? t('shell.collapse') : t('shell.expand')"
            @click="preferences.toggleSidebar()"
          >
            <AppIcon :name="sidebar === 'open' ? 'collapse' : 'expand'" />
          </button>
        </div>
      </div>
    </aside>
    <main
      id="content"
      class="shell-main"
      :inert="mobileOpen"
      tabindex="-1"
    >
      <slot name="banner" />
      <div class="main-pad">
        <ol
          v-if="route.path.startsWith('/admin') && session.can('platform.admin.access')"
          class="crumbs"
        >
          <li><RouterLink to="/admin">{{ t('ux05.administration') }}</RouterLink></li>
          <li>{{ t('shell.name') }}</li>
        </ol>
        <slot />
      </div>
    </main>
  </div>
  <ToastHost />
</template>

<style scoped>
.area-link { color: inherit; font-weight: 600; padding: 6px; font-size: 13px; }
</style>
