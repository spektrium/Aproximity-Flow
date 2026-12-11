<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TooltipProvider } from 'reka-ui'
import AppIcon from './AppIcon.vue'
import AppTooltip from './AppTooltip.vue'
import { canManage, getProject, type Project } from '../api/identity'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const props = defineProps<{ compact: boolean; project?: Project }>()
const emit = defineEmits<{ expand: [] }>()
const { t } = useI18n()
const route = useRoute()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const directProject = ref<Project>()
const project = computed(() => projectID.value ? directProject.value : props.project)
const storedKey = 'aflow.navigation.groups'
const defaults: Record<string, boolean> = {
  workspace: true, cicd: true, resources: true, infrastructure: true, administration: true,
  projectPipelines: true, pipelines: true, configuration: false, runners: false, integrations: false, access: true, settings: false,
}
function readExpanded() {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storedKey) ?? '{}')
    if (typeof saved === 'object' && saved) {
      return { ...defaults, ...Object.fromEntries(Object.entries(saved).filter(([id, value]) => id in defaults && typeof value === 'boolean')) }
    }
  } catch {
    // Invalid browser preferences fall back to the navigation defaults.
  }
  return { ...defaults }
}
const expanded = ref(readExpanded())
const projectRoute = computed(() => ['project-settings', 'project-variables', 'project-secrets'].includes(String(route.name)))
const projectID = computed(() => projectRoute.value ? String(route.params.id) : ['pipelines', 'job'].includes(String(route.name)) && typeof route.query.project === 'string' ? route.query.project : '')
const projectPipelineRoute = computed(() => ['project-variables', 'project-secrets', 'pipeline', 'job'].includes(String(route.name)) || (route.name === 'pipelines' && !!projectID.value))
watch(() => route.fullPath, () => {
  if (projectPipelineRoute.value) expanded.value.projectPipelines = true
}, { immediate: true })
watch([projectID, () => session.user?.id], async ([id, userID], _, onCleanup) => {
  directProject.value = undefined
  if (!id || !userID) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const response = await getProject(id)
    if (current && response.status === 200) directProject.value = response.body.project
  } catch {
    // The destination owns its loading and error states.
  }
}, { immediate: true })

type NavLink = { id: string; label: string; icon: string; to: RouteLocationRaw; active: boolean }
type NavItem = NavLink | { id: string; label: string; icon: string; children: NavLink[]; active: boolean }
function path(id: string, label: string, icon: string, to: string, active = route.path === to): NavLink {
  return { id, label, icon, to, active }
}
function section(id: string, label: string, icon: string, children: NavLink[]): NavItem {
  return { id, label, icon, children, active: children.some(item => item.active) }
}
const groups = computed(() => {
  const orgManager = canManage(workspace.organization?.role ?? '')
  const pipeline = route.path.startsWith('/pipelines') || route.path.startsWith('/jobs/')
  const selectedFilter = route.query.status ?? 'all'
  const admin = session.user?.platform_role === 'admin'
  const pipelines = (['all', 'running', 'failed', 'manual'] as const).map(filter => ({
    id: 'pipeline-' + filter,
    label: t(`dashboard.filters.${filter}`),
    icon: filter === 'all' ? 'list' : filter === 'running' ? 'clock' : filter === 'failed' ? 'close' : 'play',
    to: { name: 'pipelines', query: { project: typeof route.query.project === 'string' ? route.query.project : undefined, status: filter === 'all' ? undefined : filter } },
    active: pipeline && !projectID.value && !props.project && (route.name === 'pipelines' ? selectedFilter === filter : filter === 'all'),
  }))
  const items = (group: string, children: NavItem[]) => ({
    id: group, label: t(`shell.groups.${group}`), children, active: children.some(item => item.active),
  })
  return [
    items('workspace', [
      path('dashboard', t('dashboard.title'), 'dashboard', '/'),
      path('projects', t('nav.projects'), 'folder', '/projects', route.path === '/projects'),
      ...(workspace.organizations.some(org => canManage(org.role)) ? [path('import', t('git.importTitle'), 'plus', '/projects/import', route.name === 'project-import')] : []),
    ]),
    items('cicd', [
      section('pipelines', t('nav.pipelines'), 'pipeline', pipelines),
      section('configuration', t('nav.configuration'), 'code', [
        path('yaml', t('polish.pipelineYaml'), 'file', '/configuration'),
        path('modules', t('polish.modules.title'), 'box', '/modules', route.name === 'modules'),
      ]),
    ]),
    items('resources', [
      path('project-storage', t('projectStorage.title'), 'box', '/project-storage'),
      path('artifacts', t('shell.items.artifacts'), 'box', '/artifacts'),
      path('environments', t('shell.items.environments'), 'box', '/environments', route.name === 'environments'),
    ]),
    items('infrastructure', [
      path('infrastructure-states', t('states.title'), 'box', '/infrastructure/states'),
      section('runners', t('nav.runners'), 'runners', [
        path('runner-list', t('nav.runners'), 'runners', '/runners', route.name === 'runners' || route.name === 'runner-detail'),
        ...(orgManager ? [path('runner-new', t('runners.new'), 'plus', '/runners/new')] : []),
      ]),
    ]),
    items('administration', [
      section('integrations', t('polish.integrations'), 'plug', [
        path('git', t('git.title'), 'plug', '/admin/integrations', route.name === 'integrations' || route.name === 'deliveries' || route.name === 'integration-detail'),
        ...(workspace.organizations.some(org => canManage(org.role)) ? [path('git-new', t('git.add'), 'plus', '/admin/integrations/new')] : []),
        ...(admin ? [path('distribution', t('distribution.title'), 'box', '/admin/distribution', route.name === 'distribution')] : []),
        ...(admin ? [path('infrastructure', t('deployments.network'), 'settings', '/admin/infrastructure', route.name === 'infrastructure')] : []),
      ]),
      section('access', t('polish.access'), 'users', [
        path('organizations', t('nav.organizations'), 'workspace', '/organizations', route.path.startsWith('/organizations')),
        ...(admin ? [path('users', t('nav.users'), 'users', '/admin/users')] : []),
      ]),
      section('settings', t('polish.settings'), 'settings', [path('system', t('status.title'), 'health', '/system')]),
    ]),
  ]
})

watch([groups, () => route.path], ([items]) => {
  for (const group of items) {
    if (group.active) expanded.value[group.id] = true
    for (const item of group.children) {
      if ('children' in item && item.active) expanded.value[item.id] = true
    }
  }
}, { immediate: true })
watch(expanded, value => localStorage.setItem(storedKey, JSON.stringify(value)), { deep: true })

function toggle(id: string) {
  if (props.compact) {
    expanded.value[id] = true
    emit('expand')
  } else expanded.value[id] = !expanded.value[id]
}
</script>

<template>
  <TooltipProvider :delay-duration="350">
    <div
      class="sidebar-hierarchy"
      :data-compact="compact"
    >
      <section
        v-if="project"
        class="sidebar-project"
        :aria-label="t('engine.project')"
      >
        <div class="project-context-heading">
          <AppIcon name="folder" /><strong :title="project.name">{{ project.name }}</strong>
        </div>
        <div class="project-nav">
          <button
            type="button"
            class="nav-link section-toggle"
            :data-active="projectPipelineRoute"
            :aria-expanded="!compact && expanded.projectPipelines"
            aria-controls="sidebar-project-pipelines"
            :title="t('polish.projectPipelines')"
            :aria-label="t('polish.projectPipelines')"
            @click="toggle('projectPipelines')"
          >
            <AppIcon name="pipeline" /><span class="nav-text">{{ t('polish.projectPipelines') }}</span><AppIcon
              name="down"
              class="nav-caret"
              :size="13"
            />
          </button>
          <Transition name="nav-reveal">
            <div
              v-show="!compact && expanded.projectPipelines"
              id="sidebar-project-pipelines"
              :inert="!(!compact && expanded.projectPipelines)"
              class="nav-branch"
            >
              <RouterLink
                v-for="sectionName in ['runs', 'configurations']"
                :key="sectionName"
                class="nav-link"
                :to="{ name: 'pipelines', query: { project: project.id }, hash: '#' + sectionName }"
                :aria-current="route.name === 'pipelines' && (route.hash || '#runs') === '#' + sectionName ? 'page' : undefined"
              >
                <AppIcon :name="sectionName === 'runs' ? 'list' : 'file'" /><span>{{ t('polish.projectSections.' + sectionName) }}</span>
              </RouterLink>
              <RouterLink
                v-for="sectionName in ['variables', 'secrets']"
                :key="sectionName"
                class="nav-link"
                :to="{ name: 'project-' + sectionName, params: { id: project.id } }"
                :aria-current="route.name === 'project-' + sectionName ? 'page' : undefined"
              >
                <AppIcon :name="sectionName === 'variables' ? 'code' : 'key'" /><span>{{ t(sectionName === 'variables' ? 'variables.title' : 'variables.secrets') }}</span>
              </RouterLink>
            </div>
          </Transition>
          <RouterLink
            class="nav-link"
            :to="{ name: 'project-settings', params: { id: project.id } }"
            :aria-current="route.name === 'project-settings' ? 'page' : undefined"
            :aria-label="t('polish.projectSettings')"
            :title="t('polish.projectSettings')"
          >
            <AppIcon name="settings" /><span class="nav-text">{{ t('polish.projectSettings') }}</span>
          </RouterLink>
        </div>
      </section>
      <section
        v-for="group in groups"
        :key="group.id"
        class="sidebar-group"
        :data-active="group.active"
      >
        <button
          type="button"
          class="sidebar-group-heading"
          :aria-expanded="expanded[group.id]"
          :aria-controls="'sidebar-' + group.id"
          @click="toggle(group.id)"
        >
          {{ group.label }}<AppIcon
            name="down"
            :size="13"
          />
        </button>
        <Transition name="nav-reveal">
          <div
            v-show="compact || expanded[group.id]"
            :id="'sidebar-' + group.id"
            :inert="!(compact || expanded[group.id])"
          >
            <template
              v-for="item in group.children"
              :key="item.id"
            >
              <div
                v-if="'children' in item"
                class="sidebar-section"
                :data-active="item.active"
              >
                <AppTooltip
                  :label="item.label"
                  :disabled="!compact"
                >
                  <button
                    type="button"
                    class="nav-link section-toggle"
                    :title="item.label"
                    :aria-label="item.label"
                    :aria-expanded="!compact && expanded[item.id]"
                    :aria-controls="'sidebar-' + item.id"
                    @click="toggle(item.id)"
                  >
                    <AppIcon :name="item.icon" /><span class="nav-text">{{ item.label }}</span><AppIcon
                      name="down"
                      class="nav-caret"
                      :size="13"
                    />
                  </button>
                </AppTooltip>
                <Transition name="nav-reveal">
                  <div
                    v-show="!compact && expanded[item.id]"
                    :id="'sidebar-' + item.id"
                    :inert="!(!compact && expanded[item.id])"
                    class="nav-branch"
                  >
                    <RouterLink
                      v-for="child in item.children"
                      :key="child.id"
                      class="nav-link"
                      :to="child.to"
                      :title="child.label"
                      :aria-current="child.active ? 'page' : undefined"
                    >
                      <AppIcon
                        :name="child.icon"
                        :size="14"
                      /><span>{{ child.label }}</span>
                    </RouterLink>
                  </div>
                </Transition>
              </div>
              <AppTooltip
                v-else
                :label="item.label"
                :disabled="!compact"
              >
                <RouterLink
                  class="nav-link"
                  :to="item.to"
                  :title="item.label"
                  :aria-label="item.label"
                  :aria-current="item.active ? 'page' : undefined"
                >
                  <AppIcon :name="item.icon" /><span class="nav-text">{{ item.label }}</span>
                </RouterLink>
              </AppTooltip>
            </template>
          </div>
        </Transition>
      </section>
      <section
        class="sidebar-unavailable"
        :aria-label="t('shell.soon')"
      >
        <span
          class="nav-link"
          aria-disabled="true"
          :title="t('shell.soon')"
        ><AppIcon name="calendar" /><span class="nav-text">{{ t('shell.items.schedules') }}</span></span>
      </section>
    </div>
  </TooltipProvider>
</template>
