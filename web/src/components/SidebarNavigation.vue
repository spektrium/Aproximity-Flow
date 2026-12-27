<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TooltipProvider } from 'reka-ui'
import AppIcon from './AppIcon.vue'
import AppTooltip from './AppTooltip.vue'
import { canManage, getProject, listProjects, type Project } from '../api/identity'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const props = defineProps<{ compact: boolean; project?: Project }>()
const emit = defineEmits<{ expand: [] }>()
const { t } = useI18n()
const route = useRoute()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const router = useRouter()
const choices = ref<Project[]>([])
const currentProject = ref<Project>()
const storedKey = 'aflow.navigation.groups'
const defaults: Record<string, boolean> = {
  home: true, cicd: true, configuration: true, storage: true, manage: true,
  administration: true, execution: true, access: true, integrations: true,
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
const projectRoute = computed(() => ['project', 'project-access', 'project-audit', 'project-settings', 'project-variables', 'project-secrets', 'project-schedules'].includes(String(route.name)))
const contextual = ['pipelines', 'configuration', 'modules', 'environments', 'artifacts', 'infrastructure-states', 'project-storage']
const projectID = computed(() => {
  if (route.path.startsWith('/admin')) return ''
  if (projectRoute.value) return String(route.params.id)
  if (contextual.includes(String(route.name)) && typeof route.query.project === 'string') return route.query.project
  if (route.name === 'pipeline' || route.name === 'job') return props.project?.id ?? ''
  return ''
})
const project = computed(() => {
  if (!projectID.value) return undefined
  if (currentProject.value?.id === projectID.value) return currentProject.value
  return choices.value.find(item => item.id === projectID.value) ?? (props.project?.id === projectID.value ? props.project : undefined)
})
watch(projectID, async (id, _, onCleanup) => {
  currentProject.value = undefined
  if (!id) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const response = await getProject(id)
    if (current && response.status === 200 && response.body?.project) currentProject.value = response.body.project
  } catch {
    // The destination page reports a missing or forbidden project.
  }
}, { immediate: true })
watch(() => session.user?.id, async (userID, _, onCleanup) => {
  choices.value = []
  if (!userID) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const response = await listProjects()
    if (current && response.status === 200 && Array.isArray(response.body?.items)) {
      choices.value = response.body.items
      const org = project.value?.organization_id
      if (org && workspace.ready) workspace.select(org)
    }
  } catch {
    // Destination pages provide their own retry controls.
  }
}, { immediate: true })
watch([project, () => workspace.ready], ([item, ready]) => {
  if (item && ready) workspace.select(item.organization_id)
}, { immediate: true })
function switchProject(event: Event) {
  const select = event.target as HTMLSelectElement
  const id = select.value
  select.value = projectID.value
  if (!id || id === projectID.value) return
  const requirements: Record<string, string[]> = {
    'project-audit': ['audit.read'], 'project-secrets': ['secret.metadata', 'secret.manage'],
    'project-variables': ['pipeline.read'], 'project-schedules': ['pipeline.read'],
    configuration: ['pipeline.read'], artifacts: ['artifact.read'], 'project-storage': ['storage.project.read'],
    'infrastructure-states': ['state.read'], environments: ['project.read'],
  }
  const required = requirements[String(route.name)]
  const destination = choices.value.find(item => item.id === id)
  if (!destination || (required && !required.some(key => destination.permissions?.includes(key)))) {
    void router.push({ name: 'project', params: { id } })
    return
  }
  if (projectRoute.value) {
    void router.push({ name: route.name!, params: { id } })
    return
  }
  if (route.name === 'pipeline' || route.name === 'job') {
    void router.push({ name: 'pipelines', query: { project: id } })
    return
  }
  const query: Record<string, string> = { project: id }
  for (const key of ['status', 'q', 'ref'] as const) {
    const value = route.query[key]
    if (typeof value === 'string' && value) query[key] = value
  }
  void router.push({ path: route.path, hash: route.name === 'pipelines' ? route.hash : '', query })
}
type NavLink = { id: string; label: string; icon: string; to: RouteLocationRaw; active: boolean }
function path(id: string, label: string, icon: string, to: string | RouteLocationRaw, active = typeof to === 'string' && route.path === to): NavLink {
  return { id, label, icon, to, active }
}
const groups = computed(() => {
  const id = projectID.value
  const admin = session.can('platform.admin.access')
  const items = (group: string, children: NavLink[], label = t('shell.groups.' + group)) => ({
    id: group, label, children, active: children.some(item => item.active),
  })
  const teams = workspace.manageable[0]
  if (route.path.startsWith('/admin') && admin) return [
    items('administration', [
      path('workspace', t('access.return'), 'left', '/', false),
      path('overview', t('status.title'), 'health', '/admin', route.name === 'admin' || route.name === 'status'),
      path('infrastructure', t('access.infrastructure'), 'settings', '/admin/infrastructure'),
    ], t('ux05.admin.system')),
    items('access', [
      path('users', t('nav.users'), 'users', '/admin/users'),
      path('organizations', t('nav.organizations'), 'workspace', '/organizations', route.path.startsWith('/organizations')),
      path('audit', t('access.audit'), 'list', '/admin/audit'),
    ], t('ux05.admin.access')),
    items('execution', [
      path('runners', t('nav.runners'), 'runners', '/admin/runners', route.path.startsWith('/admin/runners')),
      path('distribution', t('distribution.title'), 'box', '/admin/distribution'),
    ], t('ux05.admin.execution')),
    items('integrations', [
      path('provider-network', t('providers.networkNav'), 'key', '/admin/secret-providers/network'),
    ], t('ux05.admin.integrations')),
  ]
  const teamsContext = route.name === 'organization' || route.name === 'access' || route.path.startsWith('/organizations')
    || route.path.startsWith('/integrations') || route.path.startsWith('/secret-providers')
  if (teamsContext) {
    const current = workspace.organizations.find(item => item.id === route.params.id) ?? teams
    return [items('home', [
      path('workspace', t('access.return'), 'left', '/'),
      ...(current ? [path('organization', current.name, 'workspace', '/organizations/' + current.id, route.name === 'organization')] : [path('organizations', t('nav.organizations'), 'workspace', '/organizations')]),
      ...(current && session.can('hierarchy.enabled') ? [path('groups', t('access.groups'), 'layers', '/organizations/' + current.id + '/access', route.name === 'access')] : []),
      ...(current && canManage(current.role) ? [
        path('git', t('polish.integrations'), 'plug', '/integrations', route.path.startsWith('/integrations')),
        path('providers', t('providers.title'), 'key', '/secret-providers', route.path.startsWith('/secret-providers')),
      ] : []),
    ], t('ux05.teams'))]
  }
  const resource = (key: string, label: string, icon: string, url = '/' + key) =>
    path(key, t(label), icon, url + (id ? '?project=' + encodeURIComponent(id) : ''), route.name === key)
  const granted = (permission: string) => {
    if (id) return project.value?.permissions?.includes(permission) === true
    return Array.isArray(choices.value) && choices.value.some(item => item.permissions?.includes(permission) === true)
  }
  if (id) {
    const base = '/pipelines?project=' + encodeURIComponent(id)
    const settings = '/projects/' + encodeURIComponent(id)
    const pipeline = ['pipelines', 'pipeline', 'job'].includes(String(route.name))
    const cicd = [
      path('overview', t('shell.items.overview'), 'dashboard', settings, route.name === 'project'),
      path('definitions', t('ux05.definitions'), 'layers', base + '#configurations', pipeline && route.hash === '#configurations'),
      path('runs', t('ux05.runs'), 'list', base, pipeline && route.hash !== '#configurations'),
      path('schedules', t('shell.items.schedules'), 'clock', settings + '/schedules', route.name === 'project-schedules'),
      ...(granted('project.read') ? [resource('environments', 'shell.items.environments', 'rocket')] : []),
    ]
    const configuration = [
      ...(granted('pipeline.read') ? [
        path('variables', t('variables.title'), 'file', settings + '/pipelines/variables', route.name === 'project-variables'),
        path('yaml', t('polish.pipelineYaml'), 'code', '/configuration?project=' + encodeURIComponent(id), route.name === 'configuration'),
      ] : []),
      ...(granted('secret.metadata') || granted('secret.manage') ? [path('secrets', t('variables.secrets'), 'key', settings + '/pipelines/secrets', route.name === 'project-secrets')] : []),
    ]
    const storage = [
      ...(granted('artifact.read') ? [resource('artifacts', 'shell.items.artifacts', 'box')] : []),
      ...(granted('storage.project.read') ? [resource('project-storage', 'projectStorage.title', 'database')] : []),
      ...(granted('state.read') ? [resource('infrastructure-states', 'states.title', 'graph', '/infrastructure/states')] : []),
    ]
    const manage = [
      path('access', t('ux05.access'), 'users', settings + '/access', route.name === 'project-access'),
      ...(granted('audit.read') ? [path('audit', t('access.audit'), 'list', settings + '/audit', route.name === 'project-audit')] : []),
      path('settings', t('polish.projectSettings'), 'settings', settings + '/settings', route.name === 'project-settings'),
    ]
    return [
      items('cicd', cicd, t('shell.groups.cicd')),
      ...(configuration.length ? [items('configuration', configuration, t('ux05.configuration'))] : []),
      ...(storage.length ? [items('storage', storage, t('shell.groups.storage'))] : []),
      items('manage', manage, t('ux05.manage')),
    ]
  }
  const pipeline = ['pipelines', 'pipeline', 'job'].includes(String(route.name))
  return [
    items('home', [
      path('dashboard', t('dashboard.title'), 'dashboard', '/'),
      path('projects', t('nav.projects'), 'folder', '/projects'),
      path('runs', t('ux05.runs'), 'list', '/pipelines', pipeline && route.hash !== '#configurations' && !route.query.status && route.query.attention !== '1'),
      path('attention', t('ux05.attention'), 'clock', '/pipelines?attention=1', pipeline && route.query.attention === '1'),
    ]),
    ...(teams || workspace.manageable.length ? [items('access', [
      path('teams', t('ux05.teams'), 'users', teams ? '/organizations/' + teams.id : '/organizations', route.path.startsWith('/organizations') || route.path.startsWith('/integrations') || route.path.startsWith('/secret-providers')),
    ], t('ux05.teams'))] : []),
  ]
})
watch(() => [route.name, route.hash, projectID.value], () => {
  for (const group of groups.value) if (group.active) expanded.value[group.id] = true
})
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
      <div
        v-if="projectID"
        class="sidebar-project"
      >
        <RouterLink
          class="nav-link"
          to="/projects"
          :title="t('nav.projects')"
          :aria-label="t('nav.projects')"
        >
          <AppIcon name="left" /><span class="nav-text">{{ t('ux05.allProjects') }}</span>
        </RouterLink>
        <select
          v-if="!compact"
          class="app-control"
          :aria-label="t('shell.switchProject')"
          :title="project?.name"
          :value="projectID"
          @change="switchProject"
        >
          <option
            v-for="entry in choices"
            :key="entry.id"
            :value="entry.id"
          >
            {{ workspace.multiple && choices.some(item => item.name === entry.name && item.id !== entry.id) ? entry.organization_name + ' / ' + entry.name : entry.name }}
          </option>
        </select>
      </div>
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
              <AppTooltip
                :label="item.label"
                :disabled="!compact"
              >
                <RouterLink
                  class="nav-link"
                  :to="item.to"
                  :title="item.label"
                  :aria-label="item.label"
                  :aria-current="item.active ? 'page' : 'false'"
                >
                  <AppIcon :name="item.icon" /><span class="nav-text">{{ item.label }}</span>
                </RouterLink>
              </AppTooltip>
            </template>
          </div>
        </Transition>
      </section>
    </div>
  </TooltipProvider>
</template>
