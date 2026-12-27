<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { getJSON } from '../api/client'
import { listEnvironments, type Environment } from '../api/deployments'
import { type PipelineRun } from '../api/engine'
import { listBindings, listIntegrations, type GitBinding } from '../api/git'
import { apiCode, getProject, type Project } from '../api/identity'
import { listStates, type InfrastructureState } from '../api/states'
import { useIdentityText } from '../composables/identityText'
import { formatStamp } from '../composables/runTime'
import { shellProject } from '../composables/shell'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const project = ref<Project>()
const contextProject = inject(shellProject)
watch(project, value => { if (contextProject) contextProject.value = value })
const runs = ref<PipelineRun[]>([])
const environments = ref<Environment[] | null>(null)
const states = ref<InfrastructureState[] | null>(null)
const repository = ref<GitBinding>()
const groupName = ref('')
const loading = ref(true)
const missing = ref(false)
const error = ref('')
const runsError = ref(false)
const active = ['created', 'queued', 'running', 'blocked', 'manual', 'pending', 'leased']
const recent = computed(() => runs.value.slice(0, 6))
const inProgress = computed(() => runs.value.filter(run => active.includes(run.status)).length)
const home = computed(() => `/projects/${project.value?.id ?? ''}`)

let generation = 0
watch(() => route.params.id, () => { void load() }, { immediate: true })

async function load() {
  const current = ++generation
  const id = String(route.params.id || '')
  project.value = undefined
  runs.value = []
  environments.value = null
  states.value = null
  repository.value = undefined
  groupName.value = ''
  missing.value = false
  error.value = ''
  runsError.value = false
  loading.value = true
  try {
    const result = await getProject(id)
    if (current !== generation) return
    if (result.status === 404) {
      missing.value = true
      return
    }
    if (result.status !== 200 || !result.body?.project) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    project.value = result.body.project
    await Promise.all([
      loadRuns(id, current),
      loadResources(result.body.project, current),
      loadRepository(result.body.project, current),
      loadGroup(result.body.project, current),
    ])
  } catch {
    if (current === generation) error.value = errorText('network')
  } finally {
    if (current === generation) loading.value = false
  }
}

async function loadRuns(id: string, current: number) {
  const result = await getJSON<{ items: PipelineRun[] }>(`/api/v1/projects/${encodeURIComponent(id)}/pipelines?summary=1`)
  if (current !== generation) return
  if (result.status === 200 && Array.isArray(result.body?.items)) runs.value = result.body.items
  else runsError.value = true
}

async function loadResources(item: Project, current: number) {
  const [envs, stored] = await Promise.all([
    listEnvironments(item.id),
    item.permissions?.includes('state.read') ? listStates(item.id) : Promise.resolve(null),
  ])
  if (current !== generation) return
  if (envs.status === 200 && Array.isArray(envs.body?.items)) {
    environments.value = envs.body.items.filter(environment => !environment.archived)
  }
  if (stored && stored.status === 200 && Array.isArray(stored.body)) {
    states.value = stored.body.filter(state => !state.archived_at)
  }
}

async function loadRepository(item: Project, current: number) {
  const listed = await listIntegrations(item.organization_id)
  if (current !== generation || listed.status !== 200 || !Array.isArray(listed.body?.items)) return
  const bindings = await Promise.all(listed.body.items.slice(0, 8).map(integration => listBindings(integration.id)))
  if (current !== generation) return
  for (const result of bindings) {
    const match = result.status === 200 ? result.body?.items?.find(binding => binding.project_id === item.id && !binding.removed_at) : undefined
    if (match) {
      repository.value = match
      return
    }
  }
}

async function loadGroup(item: Project, current: number) {
  if (!item.group_id || !session.can('hierarchy.enabled')) return
  const result = await getJSON<{ groups?: { id: string; name: string }[] }>(`/api/v1/organizations/${item.organization_id}/access`)
  if (current !== generation || result.status !== 200) return
  groupName.value = result.body.groups?.find(group => group.id === item.group_id)?.name ?? ''
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="loading">
      <SkeletonBlock v-if="loading" />
      <div
        v-else-if="missing || error"
        class="card dashboard-empty"
      >
        <p>{{ missing ? t('identity.notFound') : error }}</p>
        <div class="dashboard-actions">
          <button
            v-if="error"
            type="button"
            class="btn"
            data-variant="secondary"
            @click="load"
          >
            {{ t('projectHome.retry') }}
          </button>
          <RouterLink
            class="btn"
            data-variant="primary"
            to="/projects"
          >
            {{ t('projectHome.back') }}
          </RouterLink>
        </div>
      </div>
      <template v-else-if="project">
        <header class="page-head">
          <div>
            <h1>{{ project.name }}</h1>
            <p class="summary">
              {{ t('projectHome.summary') }}
            </p>
          </div>
          <div class="dashboard-actions">
            <RouterLink
              v-if="project.permissions?.includes('pipeline.run')"
              class="btn"
              data-variant="primary"
              :to="`/pipelines?project=${project.id}#configurations`"
            >
              <AppIcon name="play" />{{ t('engine.run') }}
            </RouterLink>
            <RouterLink
              class="btn"
              data-variant="secondary"
              :to="`/pipelines?project=${project.id}#runs`"
            >
              {{ t('ux05.runs') }}
            </RouterLink>
          </div>
        </header>
        <div class="dashboard-kpis dashboard-kpis-compact overview-kpis">
          <article class="card dashboard-metric">
            <span class="metric-icon"><AppIcon
              name="pipeline"
              :size="19"
            /></span>
            <div>
              <h2>{{ t('nav.pipelines') }}</h2>
              <strong>{{ runsError ? '—' : new Intl.NumberFormat(locale).format(runs.length) }}</strong>
            </div>
          </article>
          <article class="card dashboard-metric">
            <span
              class="metric-icon"
              data-tone="success"
            ><AppIcon
              name="clock"
              :size="19"
            /></span>
            <div>
              <h2>{{ t('projectHome.running') }}</h2>
              <strong>{{ runsError ? '—' : new Intl.NumberFormat(locale).format(inProgress) }}</strong>
            </div>
          </article>
        </div>
        <div class="dashboard-grid">
          <section class="dashboard-panel">
            <header>
              <h2>{{ t('projectHome.recent') }}</h2>
              <RouterLink :to="`/pipelines?project=${project.id}#runs`">
                {{ t('dashboard.viewAll') }} <AppIcon
                  name="arrow"
                  :size="13"
                />
              </RouterLink>
            </header>
            <p
              v-if="runsError"
              class="dashboard-empty"
            >
              {{ t('dashboard.unavailable') }}
              <button
                type="button"
                class="btn"
                data-variant="secondary"
                @click="load"
              >
                {{ t('projectHome.retry') }}
              </button>
            </p>
            <p
              v-else-if="!recent.length"
              class="dashboard-empty"
            >
              {{ t('projectHome.noRuns') }}
            </p>
            <div
              v-else
              class="table-wrap"
            >
              <table class="recent-table">
                <thead>
                  <tr>
                    <th scope="col">
                      #
                    </th>
                    <th scope="col">
                      {{ t('engine.status') }}
                    </th>
                    <th scope="col">
                      {{ t('engine.finished') }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="run in recent"
                    :key="run.id"
                  >
                    <td>
                      <RouterLink :to="{ name: 'pipeline', params: { id: run.id }, query: { project: project.id } }">
                        #{{ run.number }}
                      </RouterLink>
                    </td>
                    <td><StatusBadge :status="run.status" /></td>
                    <td>{{ formatStamp(run.finished_at || run.created_at, locale) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
          <div class="overview-stack">
            <section class="card">
              <h2>{{ project.name }}</h2>
              <div
                v-if="workspace.multiple"
                class="metric"
              >
                <dt>{{ t('projectHome.organization') }}</dt>
                <dd>
                  <RouterLink :to="`/organizations/${project.organization_id}`">{{ project.organization_name }}</RouterLink>
                </dd>
              </div>
              <div class="metric">
                <dt>{{ t('projectHome.role') }}</dt>
                <dd>{{ t(`identity.roles.${project.role}`) }}</dd>
              </div>
              <div
                v-if="project.group_id"
                class="metric"
              >
                <dt>{{ t('projectHome.group') }}</dt>
                <dd>
                  <RouterLink :to="`/organizations/${project.organization_id}/access/${project.group_id}`">
                    {{ groupName || t('access.groups') }}
                  </RouterLink>
                </dd>
              </div>
              <div class="metric">
                <dt>{{ t('projectHome.repository') }}</dt>
                <dd>{{ repository ? (repository.full_name || `${repository.owner}/${repository.name}`) : t('projectHome.noRepository') }}</dd>
              </div>
              <div
                v-if="repository?.default_branch"
                class="metric"
              >
                <dt>{{ t('projectHome.branch') }}</dt>
                <dd>{{ repository.default_branch }}</dd>
              </div>
              <div
                v-else-if="recent[0]?.ref"
                class="metric"
              >
                <dt>{{ t('projectHome.lastRef') }}</dt>
                <dd>{{ recent[0].ref }}</dd>
              </div>
            </section>
            <section class="card">
              <h2>{{ t('projectHome.actions') }}</h2>
              <div class="dashboard-actions">
                <RouterLink
                  v-if="project.permissions?.includes('pipeline.read')"
                  class="btn"
                  data-variant="secondary"
                  :to="`/configuration?project=${project.id}`"
                >
                  {{ t('projectHome.openYaml') }}
                </RouterLink>
                <RouterLink
                  v-if="project.permissions?.includes('pipeline.read')"
                  class="btn"
                  data-variant="secondary"
                  :to="`${home}/pipelines/variables`"
                >
                  {{ t('projectHome.openVariables') }}
                </RouterLink>
                <RouterLink
                  v-if="project.permissions?.includes('secret.metadata') || project.permissions?.includes('secret.manage')"
                  class="btn"
                  data-variant="secondary"
                  :to="`${home}/pipelines/secrets`"
                >
                  {{ t('projectHome.openSecrets') }}
                </RouterLink>
                <RouterLink
                  class="btn"
                  data-variant="secondary"
                  :to="`${home}/settings`"
                >
                  {{ t('projectHome.openSettings') }}
                </RouterLink>
                <RouterLink
                  class="btn"
                  data-variant="secondary"
                  :to="`${home}/access`"
                >
                  {{ t('projectHome.openAccess') }}
                </RouterLink>
              </div>
            </section>
            <section
              v-if="environments"
              class="dashboard-panel"
            >
              <header>
                <h2>{{ t('projectHome.environments') }}</h2>
                <RouterLink :to="`/environments?project=${project.id}`">{{ t('dashboard.viewAll') }}</RouterLink>
              </header>
              <p
                v-if="!environments.length"
                class="dashboard-empty"
              >
                {{ t('projectHome.noEnvironments') }}
              </p>
              <ul
                v-else
                class="health-list"
              >
                <li
                  v-for="environment in environments.slice(0, 6)"
                  :key="environment.id"
                >
                  <RouterLink :to="`/environments?project=${project.id}&environment=${encodeURIComponent(environment.name)}`">
                    {{ environment.name }}
                  </RouterLink>
                  <StatusBadge
                    v-if="environment.latest?.result"
                    :status="environment.latest.result"
                  />
                </li>
              </ul>
            </section>
            <section
              v-if="states"
              class="dashboard-panel"
            >
              <header>
                <h2>{{ t('projectHome.states') }}</h2>
                <RouterLink :to="`/infrastructure/states?project=${project.id}`">{{ t('dashboard.viewAll') }}</RouterLink>
              </header>
              <p
                v-if="!states.length"
                class="dashboard-empty"
              >
                {{ t('projectHome.noStates') }}
              </p>
              <ul
                v-else
                class="health-list"
              >
                <li
                  v-for="state in states.slice(0, 6)"
                  :key="state.id"
                >
                  <span>{{ state.name }}</span>
                  <span v-if="state.locked">{{ t('states.locked') }}</span>
                </li>
              </ul>
            </section>
          </div>
        </div>
      </template>
    </section>
  </AuthGate>
</template>

<style scoped>
@media (min-width:641px) { .overview-kpis { grid-template-columns:repeat(2,minmax(0,1fr)); } }
.overview-stack { display: grid; gap: 12px; min-width: 0; }
.overview-stack .card { min-width: 0; }
.metric dd { overflow-wrap: anywhere; }
.health-list { list-style: none; }
.health-list li { display: flex; justify-content: space-between; gap: 8px; min-height: 36px; align-items: center; }
</style>
