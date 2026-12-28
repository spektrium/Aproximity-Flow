<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TooltipProvider } from 'reka-ui'
import AppIcon from './AppIcon.vue'
import AppTooltip from './AppTooltip.vue'
import ProjectSwitcher from './ProjectSwitcher.vue'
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
const choicesLoading = ref(false)
const choicesFailed = ref(false)
const currentProject = ref<Project>()
const storedKey = 'aflow.navigation.groups'
const defaults: Record<string, boolean> = {
  pipelines: true, configuration: true, storage: true, manage: true,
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
  if (route.name === 'pipeline' || route.name === 'job') return props.project?.id ?? currentProject.value?.id ?? ''
  return ''
})
const project = computed(() => {
  if (!projectID.value) return undefined
  if (currentProject.value?.id === projectID.value) return currentProject.value
  return choices.value.find(item => item.id === projectID.value) ?? (props.project?.id === projectID.value ? props.project : undefined)
})
const teamOrgs = computed(() => {
  const ids = new Set<string>()
  for (const org of workspace.organizations) {
    if (canManage(org.role)) ids.add(org.id)
  }
  for (const item of choices.value) {
    if (item.permissions?.includes('group.manage')) ids.add(item.organization_id)
  }
  return workspace.organizations.filter(item => ids.has(item.id))
})
watch(projectID, async (id, _, onCleanup) => {
  if (!id) {
    currentProject.value = undefined
    return
  }
  if (props.project?.id === id) currentProject.value = props.project
  let current = true
  onCleanup(() => { current = false })
  try {
    const response = await getProject(id)
    if (current && response.status === 200 && response.body?.project) currentProject.value = response.body.project
  } catch {
    // The destination page reports a missing or forbidden project.
  }
}, { immediate: true })
watch(() => props.project, (value) => {
  if (value?.id && value.id === projectID.value) currentProject.value = value
})
async function loadChoices(userID?: string) {
  choicesFailed.value = false
  if (!userID) {
    choices.value = []
    choicesLoading.value = false
    return
  }
  choicesLoading.value = true
  try {
    const response = await listProjects()
    if (session.user?.id !== userID) return
    if (response.status === 200 && Array.isArray(response.body?.items)) {
      choices.value = response.body.items
      const org = project.value?.organization_id
      if (org && workspace.ready) workspace.select(org)
    } else choicesFailed.value = true
  } catch {
    if (session.user?.id === userID) choicesFailed.value = true
  } finally {
    if (session.user?.id === userID) choicesLoading.value = false
  }
}
watch(() => [session.user?.id, workspace.projectsRevision] as const, ([userID], previous) => {
  if (!previous || previous[0] !== userID) choices.value = []
  void loadChoices(userID)
}, { immediate: true })
watch([project, () => workspace.ready], ([item, ready]) => {
  if (item && ready) workspace.select(item.organization_id)
}, { immediate: true })
function switchProject(id: string) {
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
type NavLink = { kind: 'link'; id: string; label: string; icon: string; to: RouteLocationRaw; active: boolean }
type NavBranch = { kind: 'branch'; id: string; label: string; icon: string; children: NavLink[]; active: boolean }
type NavNode = NavLink | NavBranch
function path(id: string, label: string, icon: string, to: string | RouteLocationRaw, active = typeof to === 'string' && route.path === to): NavLink {
  return { kind: 'link', id, label, icon, to, active }
}
function branch(id: string, label: string, icon: string, children: NavLink[]): NavBranch {
  return { kind: 'branch', id, label, icon, children, active: children.some(item => item.active) }
}
const nodes = computed((): NavNode[] => {
  const id = projectID.value
  const admin = session.can('platform.admin.access')
  if (route.path.startsWith('/admin') && admin) return [
    path('workspace', t('access.return'), 'left', '/', false),
    branch('administration', t('ux05.admin.system'), 'health', [
      path('overview', t('status.title'), 'health', '/admin', route.name === 'admin' || route.name === 'status'),
      path('infrastructure', t('access.infrastructure'), 'settings', '/admin/infrastructure'),
    ]),
    branch('access', t('ux05.admin.access'), 'users', [
      path('users', t('nav.users'), 'users', '/admin/users'),
      path('organizations', t('nav.organizations'), 'workspace', '/admin/organizations', route.path.startsWith('/admin/organizations')),
      path('audit', t('access.audit'), 'list', '/admin/audit'),
    ]),
    branch('execution', t('ux05.admin.execution'), 'runners', [
      path('runners', t('nav.runners'), 'runners', '/admin/runners', route.path.startsWith('/admin/runners')),
      path('distribution', t('distribution.title'), 'box', '/admin/distribution'),
    ]),
    branch('integrations', t('ux05.admin.integrations'), 'key', [
      path('provider-network', t('providers.networkNav'), 'key', '/admin/secret-providers/network'),
    ]),
  ]
  const teamsContext = route.name === 'organization' || route.name === 'access' || route.path.startsWith('/organizations')
    || route.path.startsWith('/integrations') || route.path.startsWith('/secret-providers')
  if (teamsContext) {
    const current = workspace.organizations.find(item => item.id === route.params.id)
      ?? (teamOrgs.value.length === 1 ? teamOrgs.value[0] : undefined)
    return [
      path('workspace', t('access.return'), 'left', '/'),
      ...(current ? [path('organization', current.name, 'workspace', '/organizations/' + current.id, route.name === 'organization')] : [path('organizations', t('nav.organizations'), 'workspace', '/organizations')]),
      ...(current && session.can('hierarchy.enabled') ? [path('groups', t('access.groups'), 'layers', '/organizations/' + current.id + '/access', route.name === 'access')] : []),
      ...(current && canManage(current.role) ? [
        path('git', t('polish.integrations'), 'plug', '/integrations', route.path.startsWith('/integrations')),
        path('providers', t('providers.title'), 'key', '/secret-providers', route.path.startsWith('/secret-providers')),
      ] : []),
    ]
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
    const pipelines = [
      path('definitions', t('ux05.definitions'), 'layers', base + '#configurations', pipeline && route.hash === '#configurations'),
      path('runs', t('ux05.runs'), 'list', base, pipeline && route.hash !== '#configurations'),
      path('schedules', t('shell.items.schedules'), 'clock', settings + '/schedules', route.name === 'project-schedules'),
    ]
    const configuration = [
      ...(granted('pipeline.read') ? [path('variables', t('variables.title'), 'file', settings + '/pipelines/variables', route.name === 'project-variables')] : []),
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
      path('overview', t('shell.items.overview'), 'dashboard', settings, route.name === 'project'),
      branch('pipelines', t('ux05.pipelines'), 'pipeline', pipelines),
      ...(granted('project.read') ? [resource('environments', 'shell.items.environments', 'rocket')] : []),
      ...(configuration.length ? [branch('configuration', t('ux05.configuration'), 'file', configuration)] : []),
      ...(storage.length ? [branch('storage', t('shell.groups.storage'), 'database', storage)] : []),
      branch('manage', t('ux05.manage'), 'settings', manage),
    ]
  }
  const pipeline = ['pipelines', 'pipeline', 'job'].includes(String(route.name))
  const teams = teamOrgs.value.length === 1 ? teamOrgs.value[0] : undefined
  return [
    path('dashboard', t('dashboard.title'), 'dashboard', '/'),
    path('projects', t('nav.projects'), 'folder', '/projects'),
    path('runs', t('ux05.runs'), 'list', '/pipelines', pipeline && route.hash !== '#configurations' && !route.query.status && route.query.attention !== '1'),
    path('attention', t('ux05.attention'), 'clock', '/pipelines?attention=1', pipeline && route.query.attention === '1'),
    ...(teamOrgs.value.length ? [path('teams', t('ux05.teams'), 'users', teams ? '/organizations/' + teams.id : '/organizations', route.path.startsWith('/organizations') || route.path.startsWith('/integrations') || route.path.startsWith('/secret-providers'))] : []),
    ...(admin ? [path('administration', t('ux05.administration'), 'health', '/admin')] : []),
  ]
})
watch(() => [route.name, route.hash, projectID.value], () => {
  for (const node of nodes.value) if (node.kind === 'branch' && node.active) expanded.value[node.id] = true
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
        <ProjectSwitcher
          :project-i-d="projectID"
          :current="project"
          :choices="choices"
          :loading="choicesLoading"
          :failed="choicesFailed"
          :compact="compact"
          @select="switchProject"
          @retry="loadChoices(session.user?.id)"
          @expand="emit('expand')"
        />
      </div>
      <template
        v-for="node in nodes"
        :key="node.id"
      >
        <AppTooltip
          v-if="node.kind === 'link'"
          :label="node.label"
          :disabled="!compact"
        >
          <RouterLink
            class="nav-link"
            :to="node.to"
            :title="node.label"
            :aria-label="node.label"
            :aria-current="node.active ? 'page' : 'false'"
          >
            <AppIcon :name="node.icon" /><span class="nav-text">{{ node.label }}</span>
          </RouterLink>
        </AppTooltip>
        <section
          v-else
          class="sidebar-group"
          :data-active="node.active"
        >
          <button
            type="button"
            class="sidebar-group-heading"
            :aria-expanded="expanded[node.id]"
            :aria-controls="'sidebar-' + node.id"
            :title="node.label"
            @click="toggle(node.id)"
          >
            <AppIcon :name="node.icon" />
            <span class="nav-text">{{ node.label }}</span>
            <AppIcon
              name="down"
              :size="13"
            />
          </button>
          <Transition name="nav-reveal">
            <div
              v-show="compact || expanded[node.id]"
              :id="'sidebar-' + node.id"
              class="nav-branch"
              :inert="!(compact || expanded[node.id])"
            >
              <AppTooltip
                v-for="item in node.children"
                :key="item.id"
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
            </div>
          </Transition>
        </section>
      </template>
    </div>
  </TooltipProvider>
</template>
