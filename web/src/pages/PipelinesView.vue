<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppIcon from '../components/AppIcon.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { discoverDefinitions, listDefinitions, setDefinitionEnabled, type PipelineDefinition } from '../api/definitions'
import { listRuns, type PipelineRun } from '../api/engine'
import LaunchDialog from '../components/LaunchDialog.vue'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const toasts = useToasts()
const workspace = useWorkspaceStore()
const route = useRoute()
const router = useRouter()
const allProjects = ref<Project[]>([])
const runs = ref<PipelineRun[]>([])
const pending = ref(false)
const launchOpen = ref(false)
const definitions = ref<PipelineDefinition[]>([])
const definitionError = ref('')
const discoveryFailures = ref<{ message: string; file?: string }[]>([])
const discoverName = ref('main')
const ready = ref(false)
const loading = ref(false)
const projectError = ref('')
const error = ref('')
const options = ['running', 'failed', 'manual'] as const
const explicit = computed(() => allProjects.value.find(project => project.id === route.query.project))
const projects = computed(() => allProjects.value.filter(project => project.organization_id === (explicit.value?.organization_id ?? workspace.selected)))
const project = computed(() => explicit.value ?? projects.value[0])
const writable = computed(() => Boolean(project.value && (canManage(project.value.role) || project.value.role === 'write')))
const showConfigurations = computed(() => route.hash !== '#runs')
const showRuns = computed(() => route.hash !== '#configurations')
const status = computed(() => options.find(item => item === route.query.status) ?? '')
const search = computed(() => typeof route.query.q === 'string' ? route.query.q : '')
const visible = computed(() => {
  const keyword = search.value.trim().toLowerCase().replace(/^#/, '')
  return runs.value.filter(run => {
    const matchesStatus = !status.value
      || (status.value === 'running' && ['created', 'queued', 'running'].includes(run.status))
      || (status.value === 'failed' && run.status === 'failed')
      || (status.value === 'manual' && (run.status === 'blocked' || run.jobs.some(job => job.status === 'manual')))
    return matchesStatus && (!keyword || [String(run.number), run.sha, run.name, run.ref].some(value => value?.toLowerCase().includes(keyword)))
  })
})
let revision = 0

onMounted(() => { void loadProjects() })
onUnmounted(() => { revision++ })
watch(() => project.value?.id, () => {
  launchOpen.value = false
  discoveryFailures.value = []
  void refresh()
})
watch(() => workspace.selected, (id, previous) => {
  if (previous && explicit.value && explicit.value.organization_id !== id && route.name === 'pipelines') changeFilter('project', '')
})

async function loadProjects() {
  ready.value = false
  projectError.value = ''
  try {
    const result = await listProjects()
    if (result.status === 200) allProjects.value = result.body.items
    else projectError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    projectError.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function refresh() {
  const current = ++revision
  const id = project.value?.id
  runs.value = []
  definitions.value = []
  error.value = ''
  definitionError.value = ''
  loading.value = Boolean(id)
  if (!id) return
  try {
    const [result, documents] = await Promise.allSettled([listRuns(id), listDefinitions(id)])
    if (current !== revision) return
    if (result.status === 'fulfilled' && result.value.status === 200) runs.value = result.value.body.items
    else error.value = errorText(result.status === 'fulfilled' ? apiCode(result.value.body) || 'unknown' : 'network')
    if (documents.status === 'fulfilled' && documents.value.status === 200) definitions.value = documents.value.body.items
    else definitionError.value = errorText(documents.status === 'fulfilled' ? apiCode(documents.value.body) || 'unknown' : 'network')
  } finally {
    if (current === revision) loading.value = false
  }
}

function changeFilter(key: 'project' | 'status' | 'q', value: string) {
  void router.replace({ query: { ...route.query, [key]: value || undefined } })
}

function startRun() {
  if (!project.value || !writable.value) return
  launchOpen.value = true
}

async function discover() {
  if (pending.value || !project.value || !discoverName.value.trim()) return
  const id = project.value.id
  pending.value = true
  definitionError.value = ''
  discoveryFailures.value = []
  try {
    const result = await discoverDefinitions(session.csrf, id, `refs/heads/${discoverName.value.trim()}`)
    if (project.value?.id !== id) return
    if (result.status !== 200) {
      definitionError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    discoveryFailures.value = result.body.failures ?? []
    await refresh()
  } catch {
    if (project.value?.id === id) definitionError.value = errorText('network')
  } finally {
    pending.value = false
  }
}

async function toggleDefinition(item: PipelineDefinition) {
  if (pending.value || !project.value) return
  const id = project.value.id
  pending.value = true
  definitionError.value = ''
  try {
    const result = await setDefinitionEnabled(session.csrf, id, item.id, !item.enabled)
    if (project.value?.id !== id) return
    if (result.status === 200) await refresh()
    else definitionError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (project.value?.id === id) definitionError.value = errorText('network')
  } finally {
    pending.value = false
  }
}

async function started(id: string) {
  toasts.push('success', t('engine.banner.created'))
  await router.push({ name: 'pipeline', params: { id } })
}
</script>

<template>
  <AuthGate>
    <section
      class="pipeline-list-page"
      :aria-busy="loading || pending"
    >
      <header class="page-head">
        <div>
          <h1>{{ t(showRuns && showConfigurations ? 'engine.title' : showRuns ? 'polish.projectSections.runs' : 'polish.projectSections.configurations') }}</h1><p class="summary">
            {{ t('engine.summary') }}
          </p>
        </div>
        <div
          v-if="writable"
          class="row-actions"
        >
          <AppButton
            :disabled="loading || pending"
            @click="startRun"
          >
            <AppIcon name="play" />{{ t('engine.run') }}
          </AppButton>
        </div>
      </header>
      <div
        v-if="projectError || error || workspace.failed"
        class="alert"
        role="alert"
      >
        {{ projectError || error || t('dashboard.workspaceError') }}
        <AppButton
          variant="secondary"
          @click="projectError ? loadProjects() : workspace.failed ? workspace.load() : refresh()"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </div>
      <SkeletonBlock v-if="!ready || !workspace.ready" />
      <p
        v-else-if="!projects.length && !projectError && !workspace.failed"
        class="card dashboard-empty"
      >
        {{ t('engine.noProjects') }}
      </p>
      <template v-else-if="projects.length">
        <div class="list-filters">
          <label class="log-filter">
            <AppIcon name="search" />
            <input
              :value="search"
              class="app-control"
              type="search"
              :aria-label="t('redesign.searchPipelines')"
              :placeholder="t('redesign.searchPipelines')"
              @input="changeFilter('q', ($event.target as HTMLInputElement).value)"
            >
          </label>
          <select
            id="run-project"
            class="app-control"
            :aria-label="t('engine.project')"
            :value="project?.id"
            @change="changeFilter('project', ($event.target as HTMLSelectElement).value)"
          >
            <option
              v-for="item in projects"
              :key="item.id"
              :value="item.id"
            >
              {{ item.organization_name }} / {{ item.name }}
            </option>
          </select>
          <select
            class="app-control"
            :aria-label="t('engine.status')"
            :value="status"
            @change="changeFilter('status', ($event.target as HTMLSelectElement).value)"
          >
            <option value="">
              {{ t('redesign.allStatuses') }}
            </option>
            <option
              v-for="item in options"
              :key="item"
              :value="item"
            >
              {{ t(`dashboard.filters.${item}`) }}
            </option>
          </select>
        </div>
        <section
          v-if="showConfigurations"
          class="card definition-card"
        >
          <header class="definition-head">
            <div>
              <h2>{{ t('engine.launch.definitions') }}</h2>
              <p class="summary">
                {{ t('engine.launch.definitionsSummary') }}
              </p>
            </div>
            <form
              v-if="writable"
              class="definition-discovery"
              @submit.prevent="discover"
            >
              <input
                v-model="discoverName"
                class="app-control"
                required
                :disabled="pending"
                :aria-label="t('engine.launch.branch')"
              >
              <AppButton
                type="submit"
                variant="secondary"
                :pending="pending"
              >
                {{ t('engine.launch.discover') }}
              </AppButton>
            </form>
          </header>
          <p
            v-if="definitionError"
            class="alert"
            role="alert"
          >
            {{ definitionError }}
          </p>
          <ul
            v-if="discoveryFailures.length"
            class="alert"
            role="status"
          >
            <li
              v-for="(failure, index) in discoveryFailures"
              :key="index"
            >
              <strong v-if="failure.file">{{ failure.file }} · </strong>{{ failure.message }}
            </li>
          </ul>
          <p
            v-if="!loading && !definitions.length && !definitionError"
            class="dashboard-empty"
          >
            {{ t('engine.launch.noDefinitions') }}
          </p>
          <div
            v-else-if="definitions.length"
            class="table-wrap definition-table"
          >
            <table class="runner-table">
              <thead>
                <tr>
                  <th scope="col">
                    {{ t('engine.launch.definition') }}
                  </th>
                  <th scope="col">
                    {{ t('engine.launch.source') }}
                  </th>
                  <th scope="col">
                    {{ t('engine.status') }}
                  </th>
                  <th scope="col">
                    {{ t('engine.launch.commit') }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in definitions"
                  :key="item.id"
                >
                  <td>
                    <strong>{{ item.name }}</strong><div class="caption mono">
                      {{ item.path }}
                    </div>
                  </td>
                  <td>{{ item.source }}</td>
                  <td>
                    <AppButton
                      v-if="writable && !item.missing"
                      size="sm"
                      variant="secondary"
                      :disabled="pending"
                      @click="toggleDefinition(item)"
                    >
                      {{ item.missing ? t('engine.launch.missing') : item.enabled ? t('engine.launch.enabled') : t('engine.launch.disabled') }}
                    </AppButton>
                    <span v-else>{{ item.missing ? t('engine.launch.missing') : item.enabled ? t('engine.launch.enabled') : t('engine.launch.disabled') }}</span>
                  </td>
                  <td class="mono">
                    {{ item.commit_sha?.slice(0, 8) || '—' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <SkeletonBlock v-if="loading" />
        <div
          v-else-if="showRuns"
          class="pipeline-panel table-wrap pipeline-history"
        >
          <table
            v-if="visible.length"
            class="runner-table"
          >
            <thead>
              <tr>
                <th scope="col">
                  #
                </th><th scope="col">
                  {{ t('engine.status') }}
                </th><th scope="col">
                  {{ t('redesign.commit') }}
                </th><th scope="col">
                  {{ t('engine.jobs') }}
                </th><th scope="col">
                  {{ t('engine.duration') }}
                </th><th scope="col">
                  {{ t('engine.started') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="run in visible"
                :key="run.id"
              >
                <td>
                  <RouterLink
                    class="link-button"
                    :to="{ name: 'pipeline', params: { id: run.id } }"
                  >#{{ run.number }}</RouterLink><strong
                    v-if="run.name"
                    class="pipeline-list-name"
                    :title="run.name"
                  >{{ run.name }}</strong>
                </td>
                <td><StatusBadge :status="run.status" /></td>
                <td
                  class="mono"
                  :title="run.sha"
                >
                  {{ run.sha?.slice(0, 8) || '—' }}
                  <span
                    v-if="run.ref"
                    class="pipeline-list-ref"
                    :title="run.ref"
                  >{{ run.ref.replace(/^refs\/(heads|tags)\//, '') }}</span>
                </td>
                <td>{{ run.jobs.length }}</td>
                <td>{{ formatDuration(elapsedSeconds(run.created_at, run.finished_at), locale) }}</td>
                <td>{{ formatStamp(run.created_at, locale) }}</td>
              </tr>
            </tbody>
          </table>
          <p
            v-else-if="!error"
            class="dashboard-empty"
          >
            {{ t(runs.length ? 'redesign.noFiltered' : 'engine.empty') }}
          </p>
        </div>
        <LaunchDialog
          v-if="project"
          :open="launchOpen"
          :project-id="project.id"
          :definitions="definitions"
          @update:open="launchOpen = $event"
          @started="started"
        />
      </template>
    </section>
  </AuthGate>
</template>
