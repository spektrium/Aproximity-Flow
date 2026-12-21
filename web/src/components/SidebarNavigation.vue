<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TooltipProvider } from 'reka-ui'
import AppIcon from './AppIcon.vue'
import AppTooltip from './AppTooltip.vue'
import { canManage, listProjects, type Project } from '../api/identity'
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
const storedKey = 'aflow.navigation.groups'
const defaults: Record<string, boolean> = {
  workspace: true, cicd: true, resources: true, infrastructure: true, administration: true,
  deployment: true, storage: true, projectCI: true, projectAdmin: true,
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
const contextual = ['pipelines','configuration','modules','environments','artifacts','infrastructure-states','project-storage']
const projectID = computed(() => {
  if (route.path.startsWith('/admin')) return ''
  if (projectRoute.value) return String(route.params.id)
  if (contextual.includes(String(route.name)) && typeof route.query.project === 'string') return route.query.project
  if (route.name === 'pipeline' || route.name === 'job') return props.project?.id ?? ''
  return ''
})
const project = computed(() => {
  if (!projectID.value) return undefined
  return choices.value.find(item => item.id === projectID.value) ?? (props.project?.id === projectID.value ? props.project : undefined)
})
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
      if (org && workspace.ready && !workspace.organizations.some(item => item.id === org)) await workspace.load()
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
  const requirements: Record<string,string[]> = {
    'project-audit':['audit.read'], 'project-secrets':['secret.metadata','secret.manage'],
    'project-variables':['pipeline.read'], 'project-schedules':['pipeline.read'],
    configuration:['pipeline.read'], artifacts:['artifact.read'], 'project-storage':['storage.project.read'],
    'infrastructure-states':['state.read'], environments:['project.read'],
  }
  const required = requirements[String(route.name)]
  const destination = choices.value.find(item => item.id === id)
  if (!destination || (required && !required.some(key => destination.permissions?.includes(key)))) {
    void router.push({name:'project',params:{id}})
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
function path(id: string, label: string, icon: string, to: string, active = route.path === to): NavLink {
  return { id, label, icon, to, active }
}
const groups = computed(() => {
  const id = projectID.value
  const admin = session.can('platform.admin.access')
  const items = (group: string, children: NavLink[], label = t('shell.groups.' + group)) => ({
    id: group, label, children, active: children.some(item => item.active),
  })
  const org = workspace.organization
  const access = (orgID: string) => session.can('hierarchy.enabled') ? [path('groups', t('access.groups'), 'layers', '/organizations/' + orgID + '/access', route.name === 'access')] : []
  const git = path('git', t('polish.integrations'), 'plug', '/integrations', route.path.startsWith('/integrations'))
  const providers = path('providers', t('providers.title'), 'key', '/secret-providers', route.path.startsWith('/secret-providers'))
  if (route.path.startsWith('/admin') && admin) return [
    items('administration', [
      path('workspace', t('access.return'), 'left', '/', false),
      path('overview', t('status.title'), 'health', '/admin', route.name === 'admin' || route.name === 'status'),
      path('users', t('nav.users'), 'users', '/admin/users'),
      path('audit', t('access.audit'), 'list', '/admin/audit'),
    ], t('access.admin')),
    items('infrastructure', [
      path('runners', t('nav.runners'), 'runners', '/admin/runners', route.path.startsWith('/admin/runners')),
      path('distribution', t('distribution.title'), 'box', '/admin/distribution'),
      path('infrastructure', t('access.infrastructure'), 'settings', '/admin/infrastructure'),
      path('provider-network', t('providers.networkTitle'), 'key', '/admin/secret-providers/network'),
    ], t('access.infrastructure')),
  ]
  if (route.name === 'organization' || route.name === 'access') {
    const current = workspace.organizations.find(item => item.id === route.params.id)
    return [items('workspace', [
      path('workspace', t('access.return'), 'left', '/'),
      path('organization', current?.name || t('nav.organizations'), 'workspace', '/organizations/' + route.params.id),
      ...access(String(route.params.id)),
      ...(current && canManage(current.role) ? [git, providers] : []),
    ], t('nav.organizations'))]
  }
  const resource = (key: string, label: string, icon: string, url = '/' + key) =>
    path(key, t(label), icon, url + (id ? '?project=' + encodeURIComponent(id) : ''), route.name === key)
  const granted = (permission: string) => {
    if (id) return project.value?.permissions?.includes(permission) === true
    return Array.isArray(choices.value) && choices.value.some(item => item.permissions?.includes(permission) === true)
  }
  const deployment = [
    ...(granted('project.read') ? [resource('environments','shell.items.environments','rocket')] : []),
    ...(granted('state.read') ? [resource('infrastructure-states','states.title','graph','/infrastructure/states')] : []),
  ]
  const storage = [
    ...(granted('artifact.read') ? [resource('artifacts','shell.items.artifacts','box')] : []),
    ...(granted('storage.project.read') ? [resource('project-storage','projectStorage.title','database')] : []),
  ]
  const yaml = resource('configuration','polish.pipelineYaml','code')
  const pipeline = ['pipelines','pipeline','job'].includes(String(route.name))
  if (id) {
    const base = '/pipelines?project=' + encodeURIComponent(id)
    const settings = '/projects/' + encodeURIComponent(id)
    const cicd = [
      path('overview', t('shell.items.overview'), 'dashboard', settings, route.name === 'project'),
      path('runs', t('polish.projectSections.runs'), 'list', base + '#runs', pipeline && route.hash !== '#configurations'),
      path('configurations', t('polish.projectSections.configurations'), 'layers', base + '#configurations', pipeline && route.hash === '#configurations'),
      ...(granted('pipeline.read') ? [yaml, path('schedules', t('shell.items.schedules'), 'clock', settings + '/schedules', route.name === 'project-schedules'), path('variables', t('variables.title'), 'file', settings + '/pipelines/variables')] : []),
      ...(granted('secret.metadata') || granted('secret.manage') ? [path('secrets', t('variables.secrets'), 'key', settings + '/pipelines/secrets')] : []),
      path('modules',t('polish.modules.title'),'layers','/modules?project=' + encodeURIComponent(id),route.name === 'modules'),
    ]
    const admin = [
      path('access', t('access.effective'), 'users', settings + '/access'),
      ...(granted('audit.read') ? [path('audit', t('access.audit'), 'list', settings + '/audit', route.name === 'project-audit')] : []),
      path('settings', t('polish.projectSettings'), 'settings', settings + '/settings'),
    ]
    return [
      items('projectCI', cicd, t('shell.groups.cicd')),
      ...(deployment.length ? [items('deployment', deployment, t('shell.groups.deployment'))] : []),
      ...(storage.length ? [items('storage', storage, t('shell.groups.storage'))] : []),
      items('projectAdmin', admin, t('access.project')),
    ]
  }
  const pipelines = (['all','running','failed','manual'] as const).map((filter,index) =>
    path(filter,t('dashboard.filters.'+filter),['list','clock','close','play'][index],'/pipelines' + (index ? '?status='+filter : ''),pipeline && (route.query.status || 'all') === filter))
  return [
    items('workspace', [
      path('dashboard',t('dashboard.title'),'dashboard','/'),
      path('projects',t('nav.projects'),'folder','/projects'),
      ...(org && session.can('hierarchy.enabled') ? [path('groups', t('access.groups'), 'layers', '/organizations/' + org.id + '/access', route.name === 'access')] : []),
      ...(workspace.organizations.some(org => canManage(org.role)) ? [path('import',t('git.importTitle'),'plus','/projects/import')] : []),
    ]),
    items('cicd', [...pipelines,yaml,path('modules',t('polish.modules.title'),'layers','/modules')]),
    items('resources', [
      ...deployment,...storage,
    ]),
    items('administration', [
      path('organizations',t('nav.organizations'),'workspace','/organizations',route.path.startsWith('/organizations')),
      ...(org && canManage(org.role) ? [git, providers] : []),
    ], t('nav.organizations')),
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
          :title="t('shell.groups.workspace')"
          :aria-label="t('shell.groups.workspace')"
        >
          <AppIcon name="left" /><span class="nav-text">{{ t('shell.groups.workspace') }}</span>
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
            v-for="entry in choices.filter(p => p.organization_id === project?.organization_id)"
            :key="entry.id"
            :value="entry.id"
          >
            {{ entry.name }}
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
