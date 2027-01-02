<script setup lang="ts">
import Breadcrumbs from '../components/Breadcrumbs.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppIcon from '../components/AppIcon.vue'
import AppSelect from '../components/AppSelect.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { discoverDefinitions, listDefinitions, setDefinitionEnabled, type PipelineDefinition } from '../api/definitions'
import { listAccessibleHistory, listAttention, type AttentionItem } from '../api/history'
import { type PipelineRun } from '../api/engine'
import LaunchDialog from '../components/LaunchDialog.vue'
import { allows, apiCode, listProjects, type Project } from '../api/identity'
import { readApiFailure, type Diagnostic } from '../api/errors'
import { useApiFailure } from '../composables/apiFailure'
import { useIdentityText } from '../composables/identityText'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const { describe } = useApiFailure()
const session = useSessionStore()
const toasts = useToasts()
const workspace = useWorkspaceStore()
const route = useRoute()
const router = useRouter()
const allProjects = ref<Project[]>([])
const runs = ref<(PipelineRun & { project_name: string; job_count: number })[]>([])
const pending = ref(false)
const launchOpen = ref(false)
const definitions = ref<PipelineDefinition[]>([])
const definitionError = ref('')
const discoveryFailures = ref<Diagnostic[]>([])
const discoveryValid = ref(0)
const discoveryInvalid = computed(() => new Set(discoveryFailures.value.map(item => item.file || item.field || item.message)).size)
const discoverName = ref('main')
const ready = ref(false)
const loading = ref(false)
const projectError = ref('')
const error = ref('')
const options = ['running', 'failed', 'manual'] as const
const project = computed(() => allProjects.value.find(project => project.id === route.query.project))
const projects = computed(() => allProjects.value)
const canRun = computed(() => project.value?.permissions?.includes('pipeline.run') ?? writable.value)
const writable = computed(() => allows(project.value, 'pipeline.write'))
const showConfigurations = computed(() => route.hash === '#configurations')
const showRuns = computed(() => route.hash !== '#configurations')
const attention = computed(() => route.query.attention === '1')
const status = computed(() => attention.value ? 'attention' : (options.find(item => item === route.query.status) ?? ''))
const search = computed(() => typeof route.query.q === 'string' ? route.query.q : '')
const page = computed(() => Number(route.query.page) || 1)
const more = ref(false)
const attentionItems = ref<AttentionItem[]>([])
const attentionTotal = ref(0)
let revision = 0
let timer: ReturnType<typeof setTimeout>
onMounted(loadProjects)
onUnmounted(() => { revision++; clearTimeout(timer) })
watch(() => project.value?.id, () => {
  launchOpen.value = false
  discoveryFailures.value = []
  definitions.value = []
})
watch([ready, () => route.fullPath], () => {
  clearTimeout(timer)
  revision++
  runs.value = []
  attentionItems.value = []
  attentionTotal.value = 0
  more.value = false
  error.value = definitionError.value = ''
  if (!ready.value) return
  loading.value = true
  timer = setTimeout(refresh, search.value || route.query.ref ? 180 : 0)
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
    const readable = allProjects.value.filter(item => item.permissions?.includes('pipeline.read'))
    if (route.hash === '#configurations' && !route.query.project && readable.length === 1) {
      void router.replace({ query: { ...route.query, project: readable[0].id }, hash: '#configurations' })
    }
  }
}

async function refresh() {
  const current = ++revision
  const id = project.value?.id
  loading.value = true
  error.value = definitionError.value = ''
  const params = new URLSearchParams()
  for (const key of ['project','definition','ref','status','q','page']) {
    const value = route.query[key]
    if (typeof value === 'string' && value) params.set(key, value)
  }
  if (attention.value) params.delete('status')
  try {
    if (route.query.project && !id) {
      error.value = errorText('forbidden')
      return
    }
    const orgIDs = project.value ? [project.value.organization_id] : [...new Set(allProjects.value.map(item => item.organization_id))]
    if (attention.value && showRuns.value) {
      const listed = await listAttention(page.value, id ?? '', route.query.mine === '1', typeof route.query.reason === 'string' ? route.query.reason : '')
      if (current !== revision) return
      if (listed.status === 200) {
        attentionItems.value = listed.body.items
        attentionTotal.value = listed.body.total
        more.value = Boolean(listed.body.has_more)
        runs.value = []
      } else error.value = errorText(apiCode(listed.body) || 'unknown')
      if (id) {
        const documents = await listDefinitions(id)
        if (current !== revision) return
        if (documents.status === 200) definitions.value = documents.body.items
        else definitionError.value = errorText(apiCode(documents.body) || 'unknown')
      }
      return
    }
    attentionItems.value = []
    const [result, documents] = await Promise.allSettled([
      showRuns.value ? listAccessibleHistory(orgIDs, params) : null,
      id ? listDefinitions(id) : null,
    ])
    if (current !== revision) return
    if (result.status === 'fulfilled' && result.value?.status === 200) {
      runs.value = result.value.items as typeof runs.value
      more.value = result.value.more
    } else if (showRuns.value) error.value = errorText(result.status === 'fulfilled' ? apiCode(result.value?.body) || 'unknown' : 'network')
    if (documents.status === 'fulfilled' && documents.value?.status === 200) definitions.value = documents.value.body.items
    else if (id) {
      definitions.value = []
      definitionError.value = errorText(documents.status === 'fulfilled' ? apiCode(documents.value?.body) || 'unknown' : 'network')
    }
  } catch {
    if (current === revision) error.value = t('dashboard.unavailable')
  } finally {
    if (current === revision) loading.value = false
  }
}

function changeFilter(key: string, value: string) {
  const query: LocationQueryRaw = { ...route.query, page: undefined, [key]: value || undefined }
  if (key === 'project') {
    delete query.definition
    void router.push({ query, hash: value ? route.hash : '' })
  } else void router.replace({ query, hash: route.hash })
}
function changeAttentionOrStatus(value: string) {
  const query: LocationQueryRaw = { ...route.query, page: undefined, status: undefined, attention: undefined }
  if (value === 'attention') query.attention = '1'
  else if (value) query.status = value
  void router.replace({ query, hash: route.hash })
}

function startRun() {
  if (!project.value || !canRun.value) return
  launchOpen.value = true
}

async function discover() {
  if (pending.value || loading.value || !writable.value || !project.value || !discoverName.value.trim()) return
  const id = project.value.id
  pending.value = true
  definitionError.value = ''
  discoveryFailures.value = []
  try {
    const result = await discoverDefinitions(session.csrf, id, `refs/heads/${discoverName.value.trim()}`)
    if (project.value?.id !== id) return
    if (result.status !== 200) {
      const code = apiCode(result.body)
      if (code === 'canonical_ref_required') definitionError.value = t('git.canonicalOnly')
      else if (code === 'source_changed' || code === 'tip_changed') definitionError.value = t('git.changedTip')
      else if (code === 'files_unavailable') definitionError.value = t('git.outcomes.files_unavailable')
      else definitionError.value = describe(result.status, result.body, result.requestID).text
      return
    }
    discoveryFailures.value = readApiFailure({ failures: result.body.failures ?? [] }).diagnostics
    const failed = new Set(discoveryFailures.value.map(item => item.file).filter(Boolean))
    discoveryValid.value = (result.body.definitions ?? []).filter(item => !failed.has(item.path)).length
    await refresh()
  } catch {
    if (project.value?.id === id) definitionError.value = errorText('network')
  } finally {
    pending.value = false
  }
}

async function toggleDefinition(item: PipelineDefinition) {
  if (pending.value || loading.value || !writable.value || !project.value || item.missing) return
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
  await router.push({ name: 'pipeline', params: { id }, query: { from: route.fullPath } })
}
</script>

<template>
  <AuthGate>
    <section
      class="pipeline-list-page"
      :aria-busy="loading || pending"
    >
      <Breadcrumbs
        v-if="project"
        :items="[{label: t('nav.projects'), to: '/projects'}, {label: project.name, to: '/projects/' + project.id}, {label: t(showRuns ? 'polish.projectSections.runs' : 'ux05.definitions')}]"
      />
      <header class="page-head">
        <div>
          <h1>{{ t(attention ? 'ux05.attention' : !project && showRuns ? 'engine.title' : showRuns ? 'polish.projectSections.runs' : 'ux05.definitions') }}</h1><p class="summary">
            {{ !ready || loading ? t('ux05.loadingRuns') : attention ? (error || t('ux05.attentionCount', { count: attentionTotal })) : showConfigurations && !route.query.project ? t('ux05.pickProject') : showConfigurations ? t('engine.launch.definitionsSummary') : project ? t('engine.summary') : t('engine.workspaceSummary') }}
          </p>
        </div>
        <div
          v-if="canRun && showRuns"
          class="row-actions"
        >
          <AppButton
            :disabled="!ready || !workspace.ready || loading || pending"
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
          <label
            v-if="showRuns && !attention"
            class="log-filter"
          >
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
          <AppSelect
            v-if="!route.query.project && showRuns"
            id="run-project"
            :model-value="project?.id || ''"
            :label="t('engine.project')"
            :options="[{ value: '', label: t('engine.allProjects') }, ...projects.map(item => ({ value: item.id, label: projects.some(other => other.id !== item.id && other.name === item.name) ? item.organization_name + ' / ' + item.name : item.name }))]"
            @update:model-value="changeFilter('project', $event)"
          />
          <input
            v-if="showRuns && !attention"
            type="search"
            class="app-control"
            :placeholder="t('engine.launch.branch')"
            :aria-label="t('engine.launch.branch')"
            :value="route.query.ref"
            @input="changeFilter('ref', ($event.target as HTMLInputElement).value)"
          >
          <AppSelect
            v-if="showRuns && !attention && project && definitions.length"
            :model-value="typeof route.query.definition === 'string' ? route.query.definition : ''"
            :label="t('engine.launch.definition')"
            :options="[{ value: '', label: t('engine.allDocuments') }, ...definitions.map(doc => ({ value: doc.id, label: doc.name }))]"
            @update:model-value="changeFilter('definition', $event)"
          />
          <AppSelect
            v-if="showRuns"
            :model-value="status"
            :label="t('engine.status')"
            :options="[{ value: '', label: t('redesign.allStatuses') }, { value: 'attention', label: t('ux05.attention') }, ...options.map(item => ({ value: item, label: t(`dashboard.filters.${item}`) }))]"
            @update:model-value="changeAttentionOrStatus"
          />
        </div>
        <div
          v-if="ready && showConfigurations && !route.query.project"
          class="card"
        >
          <ul class="plain-list">
            <li
              v-for="item in projects.filter(entry => entry.permissions?.includes('pipeline.read'))"
              :key="item.id"
            >
              <RouterLink :to="{ name: 'pipelines', query: { project: item.id }, hash: '#configurations' }">
                {{ projects.some(other => other.id !== item.id && other.name === item.name) ? item.organization_name + ' / ' + item.name : item.name }}
              </RouterLink>
            </li>
          </ul>
        </div>
        <section
          v-if="ready && showConfigurations && project"
          class="card definition-card"
        >
          <header class="definition-head">
            <div>
              <h2>{{ t('engine.launch.definitions') }}</h2>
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
                :disabled="loading || !discoverName.trim()"
              >
                {{ t('engine.launch.discover') }}
              </AppButton>
            </form>
          </header>
          <SkeletonBlock v-if="loading" />
          <p
            v-if="definitionError"
            class="alert"
            role="alert"
          >
            {{ definitionError }}
          </p>
          <div
            v-if="discoveryFailures.length"
            class="alert discovery-alert"
            role="status"
          >
            <p>{{ t('ops.partialDiscovery', { valid: discoveryValid, invalid: discoveryInvalid }) }}</p>
            <strong>{{ t('ops.invalidDocuments') }}</strong>
            <ul class="discovery-failures">
              <li
                v-for="(failure, index) in discoveryFailures"
                :key="index"
              >
                <strong>{{ [failure.file, failure.field].filter(Boolean).join(' · ') }}</strong>
                <span v-if="failure.line"> · {{ failure.line }}{{ failure.column ? ':' + failure.column : '' }}</span>
                <div>{{ failure.message }}</div>
                <div v-if="failure.suggestion">
                  {{ failure.suggestion }}
                </div>
              </li>
            </ul>
          </div>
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
                  :data-selected="route.query.definition === item.id"
                >
                  <td>
                    <strong>{{ item.name }}</strong><div class="caption mono">
                      {{ item.path }}
                    </div>
                    <RouterLink :to="{ path: '/configuration', query: { project: project.id, definition: item.id } }">{{ t('polish.pipelineYaml') }}</RouterLink>
                  </td>
                  <td>{{ item.source }}</td>
                  <td>
                    <div
                      v-if="item.source === 'git' && !item.missing && !item.snapshot_id"
                      class="caption"
                    >
                      {{ t('git.invalidConfig') }}
                    </div>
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
        <p
          v-if="showRuns && definitionError"
          role="alert"
          class="alert"
        >
          {{ definitionError }}
        </p>
        <SkeletonBlock v-if="loading" />
        <div
          v-else-if="showRuns && attention && !error"
          class="pipeline-panel attention-page"
        >
          <div
            class="attention-filters"
            role="group"
            :aria-label="t('ux05.attentionFilter')"
          >
            <AppButton
              size="sm"
              :variant="route.query.mine === '1' ? 'secondary' : 'primary'"
              @click="changeFilter('mine', '')"
            >
              {{ t('ux05.attentionAll') }}
            </AppButton>
            <AppButton
              size="sm"
              :variant="route.query.mine === '1' ? 'primary' : 'secondary'"
              @click="changeFilter('mine', '1')"
            >
              {{ t('ux05.attentionMine') }}
            </AppButton>
            <RouterLink :to="{ path: '/pipelines', query: { project: project?.id, status: 'failed' } }">{{ t('dashboard.archive') }}</RouterLink>
          </div>
          <p
            v-if="!attentionItems.length && attentionTotal > 0 && page > 1"
            class="dashboard-empty"
          >
            {{ t('ux05.attentionLastPage') }}
            <AppButton
              size="sm"
              variant="secondary"
              @click="changeFilter('page', '1')"
            >
              {{ t('ux05.attentionFirst') }}
            </AppButton>
          </p>
          <p
            v-else-if="!attentionItems.length"
            class="dashboard-empty"
          >
            {{ t('ux05.attentionEmpty') }}
          </p>
          <ul
            v-else
            class="attention-list"
          >
            <li
              v-for="item in attentionItems"
              :key="item.id"
            >
              <RouterLink :to="{ name: 'pipeline', params: { id: item.run_id }, query: { project: item.project_id, job: item.job_name ? item.job_id : undefined } }">
                #{{ item.run_number }} {{ item.run_name }}<template v-if="item.job_name"> · {{ item.job_name }}</template>
              </RouterLink>
              <span>{{ item.project_name }}</span>
              <StatusBadge :status="item.status" />
              <small>{{ item.reason === 'approval' ? (item.can_act ? t('ux05.canApprove') : t('ux05.cannotApprove')) : (item.can_act ? t('ux05.canAct') : t('ux05.viewOnly')) }}</small>
            </li>
          </ul>
        </div>
        <div
          v-else-if="showRuns"
          class="pipeline-panel table-wrap pipeline-history"
        >
          <table
            v-if="runs.length"
            class="runner-table"
          >
            <thead>
              <tr>
                <th scope="col">
                  {{ t('engine.project') }} / #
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
                v-for="run in runs"
                :key="run.id"
              >
                <td>
                  <strong
                    class="pipeline-project-name"
                    :title="run.project_name"
                  >{{ run.project_name }}</strong>
                  <RouterLink
                    class="link-button"
                    :to="{ name: 'pipeline', params: { id: run.id }, query: { from: route.fullPath, project: run.project_id } }"
                  >#{{ run.number }}</RouterLink><strong
                    v-if="run.name"
                    class="pipeline-list-name"
                    :title="run.name"
                  >{{ run.name }}</strong>
                </td>
                <td>
                  <StatusBadge :status="run.status" /><div class="caption">
                    {{ run.trigger }}
                  </div>
                </td>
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
                <td>{{ run.job_count }}</td>
                <td>{{ formatDuration(elapsedSeconds(run.created_at, run.finished_at), locale) }}</td>
                <td>{{ formatStamp(run.created_at, locale) }}</td>
              </tr>
            </tbody>
          </table>
          <p
            v-else-if="!error"
            class="dashboard-empty"
          >
            {{ t(search || status || route.query.ref || route.query.definition || page > 1 ? 'redesign.noFiltered' : 'engine.empty') }}
          </p>
        </div>
        <div
          v-if="showRuns && (more || page > 1)"
          class="row-actions"
        >
          <AppButton
            variant="secondary"
            :disabled="page <= 1"
            @click="changeFilter('page',String(page-1))"
          >
            {{ t('access.previous') }}
          </AppButton>
          <span>{{ page }}</span>
          <AppButton
            variant="secondary"
            :disabled="!more"
            @click="changeFilter('page',String(page+1))"
          >
            {{ t('access.next') }}
          </AppButton>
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
