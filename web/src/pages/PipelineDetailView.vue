<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import { defaults, pickJob, useWorkspace } from '../features/runWorkspace'
import ActionMenu from '../components/ActionMenu.vue'
import AppButton from '../components/AppButton.vue'
import AppIcon from '../components/AppIcon.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import JobInspector from '../components/JobInspector.vue'
import PipelineJobs from '../components/PipelineJobs.vue'
import PipelineGraph from '../components/PipelineGraph.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import StatusIcon from '../components/StatusIcon.vue'
import { listArtifacts, type ArtifactFile } from '../api/artifacts'
import { cancelRun, getRun, playJob, rerunPipeline, retryJob, type JobRun, type PipelineRun } from '../api/engine'
import { allows, apiCode, getProject, type Project } from '../api/identity'
import { pipelineWaitKey } from '../features/waitReason'
import { useIdentityText } from '../composables/identityText'
import { formatDuration, formatStamp, runningDuration } from '../composables/runTime'
import { shellProject } from '../composables/shell'
import { useSessionStore } from '../stores/session'
import { playVisible, type PlayReport } from '../features/jobGroups'
import { useToasts } from '../stores/toasts'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const toasts = useToasts()
const run = ref<PipelineRun>()
const project = ref<Project>()
const contextProject = inject(shellProject)
const now = ref(Date.now())
watch(project, value => { if (contextProject) contextProject.value = value })
const pending = ref('')
const error = ref('')
const loadError = ref('')
const missing = ref(false)
const confirmAction = ref<'cancel' | 'rerun' | 'retry' | 'playGroup'>()
const confirmJobId = ref<string>()
const playReport = ref<PlayReport>([])
const confirmGroupName = ref('')
const confirmGroupIds = ref<string[]>([])
const rerunKey = ref<string>()
const unknownBody = 'polish.unknownRetryBody'
const artifacts = ref<ArtifactFile[]>([])
const artifactsLoading = ref(false)
const artifactsError = ref('')
const tabs = ['overview', 'jobs', 'logs', 'artifacts'] as const
const tab = computed(() => tabs.find(item => item === route.query.tab) ?? 'overview')
const { root, prefs, layout, narrow, horizontal, split, graphHeight, start, move, stop, keydown } =
  useWorkspace(computed(() => session.user?.id), tab)
const pipelineGraph = ref<InstanceType<typeof PipelineGraph>>()
const previousJob = ref<string>()
const selectedJob = computed(() => pickJob(orderedJobs.value, route.query.job, previousJob.value))
const failedJobs = computed(() => orderedJobs.value.filter(job => job.status === 'failed'))
const deliveredRef = computed(() => run.value?.ref?.replace(/^refs\/(heads|tags)\//, ''))
const refLabel = computed(() => {
  const name = run.value?.system?.ref_name || deliveredRef.value
  if (!name) return ''
  return run.value?.system?.ref_type === 'tag' ? t('engine.refTag', { name }) : name
})
const triggerKey = computed(() => run.value?.system?.trigger || run.value?.trigger || '')
const visibleSHA = computed(() => run.value?.system?.short_sha || run.value?.sha?.slice(0, 8) || '')
const rerunnable = computed(() => Boolean(retry.value && run.value?.finished_at))
const runDuration = computed(() => formatDuration(runningDuration(run.value?.created_at, run.value?.finished_at, run.value?.status === 'running', now.value), locale.value))
const menu = computed(() => [
  ...(run.value?.sha ? [{ id: 'sha', label: t('polish.copyCommit'), icon: 'copy' }] : []),
  { id: 'link', label: t('polish.copyLink'), icon: 'copy' },
  ...(rerunnable.value && failedJobs.value.length ? [{ id: 'rerun', label: t('polish.rerun'), icon: 'refresh', disabled: pending.value !== '' }] : []),
])
const runArtifacts = computed(() => {
  const jobIDs = new Set(run.value?.jobs.map(job => job.id))
  return artifacts.value.filter(artifact => jobIDs.has(artifact.job_id))
})
const writable = computed(() => allows(project.value, 'pipeline.write'))
const granted = (key: string) => project.value?.permissions?.includes(key) ?? writable.value
const retry = computed(() => granted('pipeline.retry'))
const play = computed(() => granted('job.manual.run'))
const cancel = computed(() => granted('pipeline.cancel'))
const cancelable = computed(() => run.value && !run.value.cancel_requested && ['created', 'queued', 'running', 'blocked'].includes(run.value.status))
const stages = computed(() => {
  const jobs = run.value?.jobs ?? []
  const names = new Set(jobs.map(job => job.stage))
  return [...new Set([...(run.value?.stages ?? []), ...names])].filter(name => names.has(name))
})
const orderedJobs = computed(() => stages.value.flatMap(stage => {
  const jobs = run.value?.jobs.filter(job => job.stage === stage) ?? []
  const byName = new Map(jobs.map(job => [job.name, job]))
  const visited = new Set<string>()
  const ordered: JobRun[] = []
  function add(job: JobRun) {
    if (visited.has(job.name)) return
    visited.add(job.name)
    for (const need of job.needs) {
      const dependency = byName.get(need)
      if (dependency) add(dependency)
    }
    ordered.push(job)
  }
  jobs.forEach(add)
  return ordered
}))
const criticalBanner = computed(() => ['failed', 'blocked', 'unknown', 'canceled'].includes(run.value?.status ?? ''))
const reconciling = ref('')
const bannerText = computed(() => {
  if (reconciling.value && run.value?.jobs.some(job => job.id === reconciling.value && job.status === 'awaiting_approval')) return t('ux05.syncing')
  return run.value ? t(pipelineWaitKey(run.value.status, run.value.jobs)) : ''
})
function reconcile(id: string, status: string) {
  if (!run.value || id !== selectedJob.value?.id || pending.value) return
  if (status !== 'pending') reconciling.value = id
  void refresh(run.value.id, ++generation)
}
let generation = 0
let timer: number | undefined
let artifactGeneration = 0

watch(selectedJob, job => { previousJob.value = job?.id })
watch([() => route.params.id, () => session.user?.id, () => route.query.project], ([id, userID]) => {
  generation++
  previousJob.value = undefined
  reconciling.value = ''
  window.clearTimeout(timer)
  run.value = undefined
  project.value = undefined
  error.value = ''
  loadError.value = ''
  pending.value = ''
  missing.value = false
  playReport.value = []
  confirmAction.value = undefined
  confirmJobId.value = undefined
  rerunKey.value = undefined
  if (typeof id === 'string' && userID) void refresh(id, generation)
}, { immediate: true })

// A retry can finish between two reads, leaving the run status unchanged.
const artifactVersion = computed(() => run.value?.jobs.map(job =>
  [job.id, job.status, job.attempts.at(-1)?.id].join('/')
).join(','))
watch([() => run.value?.project_id, tab, artifactVersion], ([projectID, activeTab]) => {
  artifactGeneration++
  artifacts.value = []
  artifactsError.value = ''
  artifactsLoading.value = false
  if (projectID && activeTab === 'artifacts') void loadArtifacts(projectID, artifactGeneration)
})

function resume() {
  const id = route.params.id
  if (document.hidden || pending.value || !session.user || missing.value || typeof id !== 'string') return
  void refresh(id, ++generation, true)
}
function visibility() {
  if (document.hidden) window.clearTimeout(timer)
  else resume()
}
document.addEventListener('visibilitychange', visibility)
window.addEventListener('focus', resume)
window.addEventListener('online', resume)

onUnmounted(() => {
  document.removeEventListener('visibilitychange', visibility)
  window.removeEventListener('focus', resume)
  window.removeEventListener('online', resume)
  if (contextProject) contextProject.value = undefined
  generation++
  artifactGeneration++
  window.clearTimeout(timer)
})

function inaccessible() {
  run.value = undefined
  project.value = undefined
  confirmAction.value = undefined
  playReport.value = []
  missing.value = true
  loadError.value = error.value = ''
}

async function refresh(id: string, current: number, checkAccess = false) {
  window.clearTimeout(timer)
  try {
    const result = await getRun(id)
    if (current !== generation) return
    if ([401, 403, 404].includes(result.status) ||
      (result.status === 200 && route.query.project && result.body?.project_id !== route.query.project)) {
      inaccessible()
      return
    }
    if (result.status !== 200 || !result.body?.id) {
      loadError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    const reopened = Boolean(run.value?.finished_at && !result.body.finished_at)
    run.value = result.body
    if (!run.value.jobs.some(job => job.id === reconciling.value && job.status === 'awaiting_approval')) reconciling.value = ''
    now.value = Date.now()
    missing.value = false
    loadError.value = ''
    if (checkAccess || reopened || project.value?.id !== result.body.project_id) {
      const details = await getProject(result.body.project_id)
      if (current !== generation) return
      if ([401, 403, 404].includes(details.status)) inaccessible()
      else if (details.status === 200) project.value = details.body.project
      else {
        project.value = undefined
        loadError.value = errorText('service')
      }
    }
  } catch {
    if (current === generation) loadError.value = errorText('network')
  } finally {
    if (current === generation && !missing.value && !document.hidden) {
      const active = ['created', 'queued', 'running', 'blocked'].includes(run.value?.status ?? '') ||
        run.value?.jobs.some(job => job.status === 'awaiting_approval')
      // A single timer for the visible run. Successful closed runs refresh on focus only.
      if (active || loadError.value || run.value?.jobs.some(canRetry)) {
        timer = window.setTimeout(() => {
          if (!pending.value && current === generation && !document.hidden) void refresh(id, current)
        }, active && !loadError.value ? 2000 : 15000)
      }
    }
  }
}

async function loadArtifacts(projectID: string, current: number) {
  artifactsLoading.value = true
  artifactsError.value = ''
  try {
    const result = await listArtifacts(projectID)
    if (current !== artifactGeneration) return
    if (result.status === 200) artifacts.value = result.body.items
    else artifactsError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current === artifactGeneration) artifactsError.value = errorText('network')
  } finally {
    if (current === artifactGeneration) artifactsLoading.value = false
  }
}

function updateTab(value: string | number) {
  void router.replace({ query: { ...route.query, tab: value === 'overview' ? undefined : String(value) } })
}
function selectJob(id: string, showLog = false) {
  prefs.value.closed = false
  void router.replace({ query: { ...route.query, job: id, tab: showLog ? 'logs' : route.query.tab } })
}
function canRetry(job: JobRun) {
  return ['failed', 'unknown', 'canceled', 'approval_rejected', 'approval_expired'].includes(job.status)
}
async function handleMenu(action: string) {
  if (action === 'rerun' && rerunnable.value && !pending.value) {
    confirmAction.value = 'rerun'
    return
  }
  const value = action === 'sha' ? run.value?.sha : action === 'link' ? window.location.href : undefined
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    toasts.push('success', t('redesign.copied'))
  } catch {
    toasts.push('error', t('redesign.copyError'))
  }
}
function actOnJob(kind: 'play' | 'retry', id: string) {
  const job = orderedJobs.value.find(item => item.id === id)
  if (kind === 'retry' && job?.status === 'unknown') {
    confirmJobId.value = id
    confirmAction.value = 'retry'
    return
  }
  return act(kind, job)
}
function requestPlayGroup(payload: { name: string; ids: string[] }) {
  if (!payload.ids.length || pending.value) return
  confirmGroupName.value = payload.name
  confirmGroupIds.value = payload.ids
  confirmAction.value = 'playGroup'
}
function confirmOperation() {
  if (!confirmAction.value) return
  const job = confirmAction.value === 'retry' ? orderedJobs.value.find(item => item.id === confirmJobId.value) : undefined
  void act(confirmAction.value, job, confirmAction.value === 'retry' || run.value?.status === 'unknown')
}
async function act(kind: 'retry' | 'play' | 'cancel' | 'retryFailed' | 'rerun' | 'playGroup', job?: JobRun, confirmUnknown = false) {
  if (pending.value || !run.value) return
  if (!(kind === 'cancel' ? cancel.value : kind === 'play' || kind === 'playGroup' ? play.value : retry.value)) return
  if (kind === 'cancel' && !cancelable.value) return
  if (kind === 'retry' && (!job || !canRetry(job))) return
  if (kind === 'play' && (job?.status !== 'manual' || job.play_blocked)) return
  if (kind === 'playGroup' && !confirmGroupIds.value.length) return
  if (kind === 'retryFailed' && !failedJobs.value.length) return
  if (kind === 'rerun' && !rerunnable.value) return
  const id = run.value.id
  const groupIds = [...confirmGroupIds.value]
  playReport.value = []
  const current = ++generation
  window.clearTimeout(timer)
  pending.value = job?.id ?? kind
  confirmAction.value = undefined
  confirmJobId.value = undefined
  error.value = ''
  try {
    if (kind === 'rerun') {
      rerunKey.value ??= Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
      const result = await rerunPipeline(session.csrf, id, rerunKey.value, confirmUnknown)
      if (current !== generation) return
      if ((result.status === 200 || result.status === 201) && result.body?.id) {
        toasts.push('success', t('redesign.actionDone'))
        await router.push({ name: 'pipeline', params: { id: result.body.id } })
      } else error.value = errorText(apiCode(result.body) || 'unknown')
    } else if (kind === 'playGroup') {
      const report = await playVisible(groupIds, orderedJobs.value, id => playJob(session.csrf, id), () => current === generation)
      if (current !== generation) return
      playReport.value = report
    } else if (kind === 'retryFailed') {
      const results = await Promise.allSettled(failedJobs.value.map(item => retryJob(session.csrf, item.id)))
      if (current !== generation) return
      const succeeded = results.filter(result => result.status === 'fulfilled' && result.value.status === 204).length
      if (succeeded !== results.length) error.value = t('polish.retryPartial', { succeeded, total: results.length })
      else toasts.push('success', t('redesign.actionDone'))
    } else {
      const result = kind === 'cancel' ? await cancelRun(session.csrf, id)
        : kind === 'retry' ? await retryJob(session.csrf, job!.id, confirmUnknown) : await playJob(session.csrf, job!.id)
      if (current !== generation) return
      if (result.status === 204) toasts.push('success', t('redesign.actionDone'))
      else error.value = errorText(apiCode(result.body) || 'unknown')
    }
  } catch {
    if (current === generation) error.value = errorText('network')
  } finally {
    if (current === generation) {
      pending.value = ''
      await refresh(id, current)
    }
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="pipeline-detail"
      :aria-busy="pending !== ''"
    >
      <p
        v-if="missing"
        class="alert"
        role="alert"
      >
        {{ t('engine.missing') }}
      </p>
      <div
        v-if="error || loadError"
        class="alert"
        role="alert"
      >
        {{ error || loadError }}
        <AppButton
          v-if="loadError"
          variant="secondary"
          @click="refresh(String(route.params.id), ++generation)"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </div>
      <details
        v-if="playReport.length"
        class="play-report"
        :open="playReport.some(row => row.outcome !== 'accepted')"
      >
        <summary role="status">
          {{ t('polish.playPartial', { succeeded: playReport.filter(row => row.outcome === 'accepted').length, total: playReport.length }) }}
        </summary>
        <ul class="play-targets">
          <li
            v-for="row in playReport"
            :key="row.id"
          >
            <strong>{{ row.name }}</strong>
            <span>{{ t(`polish.playResult.${row.outcome}`) }}</span>
          </li>
        </ul>
      </details>
      <SkeletonBlock v-if="!run && !missing && !loadError" />
      <template v-if="run">
        <p
          v-if="run.path_filter_warning"
          class="caption"
        >
          {{ t(`engine.pathFilters.${run.path_filter_warning}`) }}
        </p>
        <header class="pipeline-header">
          <nav :aria-label="t('shell.breadcrumb')">
            <ol class="crumbs">
              <li><RouterLink to="/projects">{{ t('nav.projects') }}</RouterLink></li>
              <li v-if="project">
                <RouterLink :to="{ name: 'project', params: { id: project.id } }">{{ project.name }}</RouterLink>
              </li>
              <li><RouterLink :to="typeof route.query.from === 'string' && /^\/pipelines(?:[?#]|$)/.test(route.query.from) ? route.query.from : { name: 'pipelines', query: { project: run.project_id } }">{{ t('nav.pipelines') }}</RouterLink></li>
              <li aria-current="page">
                #{{ run.number }}
              </li>
            </ol>
          </nav>
          <div class="pipeline-heading">
            <StatusIcon
              :status="run.status"
              :size="17"
            />
            <div class="pipeline-identity">
              <h1><span>{{ t('engine.runNumber', { number: run.number }) }}</span> <strong>{{ run.name || project?.name }}</strong></h1>
              <div class="run-meta">
                <StatusBadge :status="run.status" />
                <span
                  v-if="run.trust_reason"
                  class="metadata-chip"
                  :title="run.trust_reason"
                >{{ run.protected ? t('engine.protectedRun') : t('engine.unprotectedRun') }}</span>
                <span
                  v-if="refLabel"
                  class="metadata-chip metadata-ref"
                  :title="run.ref"
                ><AppIcon
                  name="branch"
                  :size="14"
                />{{ refLabel }}</span>
                <button
                  v-if="run.sha"
                  type="button"
                  class="metadata-chip copy-commit mono"
                  :title="run.sha"
                  :aria-label="t('polish.copyCommit')"
                  @click="handleMenu('sha')"
                >
                  <AppIcon
                    name="commit"
                    :size="14"
                  />{{ visibleSHA }}<AppIcon
                    name="copy"
                    :size="12"
                  />
                </button>
                <span v-if="run.initiator"><AppIcon
                  name="person"
                  :size="14"
                />{{ run.initiator }}</span>
                <span v-if="triggerKey"><AppIcon
                  :name="triggerKey === 'webhook' || triggerKey === 'push' || triggerKey === 'tag' ? 'webhook' : 'play'"
                  :size="14"
                />{{ t(`polish.trigger.${triggerKey}`) }}</span>
                <span><AppIcon
                  name="clock"
                  :size="14"
                />{{ formatStamp(run.created_at, locale) }}</span>
                <span v-if="runDuration !== '—'"><AppIcon
                  name="health"
                  :size="14"
                />{{ runDuration }}</span>
              </div>
            </div>
            <div class="run-actions">
              <div
                v-if="retry && failedJobs.length"
                class="button-split"
              >
                <AppButton
                  :pending="pending === 'retryFailed'"
                  :disabled="pending !== ''"
                  @click="act('retryFailed')"
                >
                  <AppIcon name="refresh" />{{ t('polish.retryFailed') }}
                </AppButton>
                <ActionMenu
                  icon="down"
                  :label="t('polish.pipelineActions')"
                  :items="menu"
                  @select="handleMenu"
                />
              </div>
              <AppButton
                v-else-if="rerunnable"
                variant="secondary"
                :pending="pending === 'rerun'"
                :disabled="pending !== ''"
                @click="confirmAction = 'rerun'"
              >
                <AppIcon name="refresh" />{{ t('polish.rerun') }}
              </AppButton>
              <AppButton
                v-if="cancel"
                variant="outline"
                :disabled="!cancelable || pending !== ''"
                @click="confirmAction = 'cancel'"
              >
                <AppIcon name="slash" />{{ t('engine.cancel') }}
              </AppButton>
              <ActionMenu
                v-if="!retry || !failedJobs.length"
                :label="t('polish.pipelineActions')"
                :items="menu"
                @select="handleMenu"
              />
            </div>
          </div>
        </header>
        <details
          v-if="run.inputs?.length"
          class="run-inputs"
        >
          <summary>{{ t('engine.runInputs') }}</summary>
          <dl>
            <template
              v-for="input in run.inputs"
              :key="input.name"
            >
              <dt>{{ input.label || input.name }}</dt>
              <dd>{{ JSON.stringify(input.value) }}</dd>
            </template>
          </dl>
        </details>
        <details
          v-if="run.system"
          class="system-context"
        >
          <summary>{{ t('engine.systemContext') }}</summary>
          <p class="caption">
            {{ t('engine.systemContextHint') }}
          </p>
          <dl>
            <template
              v-for="item in run.system.variables"
              :key="item.name"
            >
              <dt><code>{{ item.name }}</code></dt>
              <dd class="mono">
                {{ item.value }}
              </dd>
            </template>
          </dl>
        </details>
        <TabsRoot
          class="pipeline-tabs"
          :model-value="tab"
          @update:model-value="updateTab"
        >
          <TabsList
            class="tabs-list"
            :aria-label="t('nav.pipelines')"
          >
            <TabsTrigger
              v-for="item in tabs"
              :key="item"
              :value="item"
            >
              <AppIcon
                :name="item === 'overview' ? 'pipeline' : item === 'jobs' ? 'box' : item === 'logs' ? 'code' : 'folder'"
                :size="14"
              />
              {{ t(`engine.${item}`) }}
              <span
                v-if="item === 'jobs'"
                class="tab-count"
              >{{ run.jobs.length }}</span>
            </TabsTrigger>
            <div
              v-if="selectedJob && tab === 'overview'"
              class="run-layout"
            >
              <AppButton
                v-for="side in [false, true]"
                :key="String(side)"
                size="sm"
                variant="ghost"
                :pressed="(prefs.side && !narrow) === side"
                :disabled="side && narrow"
                @click="prefs.side = side; prefs.closed = false"
              >
                {{ t(side ? 'ux05.side' : 'ux05.bottom') }}
              </AppButton>
              <AppButton
                v-if="!prefs.closed"
                size="sm"
                variant="ghost"
                @click="prefs.closed = true"
              >
                {{ t('ux05.collapseInspector') }}
              </AppButton>
              <AppButton
                size="sm"
                variant="ghost"
                :aria-label="t('ux05.resetWorkspace')"
                :title="t('ux05.resetWorkspace')"
                @click="prefs = defaults(); pipelineGraph?.resetView()"
              >
                <AppIcon name="refresh" />
              </AppButton>
            </div>
            <select
              v-if="selectedJob && tab === 'logs'"
              class="app-control run-picker"
              :aria-label="t('engine.jobs')"
              :value="selectedJob.id"
              @change="selectJob(($event.target as HTMLSelectElement).value)"
            >
              <option
                v-for="job in orderedJobs"
                :key="job.id"
                :value="job.id"
              >
                {{ job.display_name || job.name }} · {{ t('engine.state.' + job.status) }}
              </option>
            </select>
          </TabsList>
          <TabsContent
            force-mount
            :value="tab"
          >
            <div
              v-if="criticalBanner"
              class="pipeline-banner"
              :data-status="run.status"
            >
              <StatusIcon :status="run.status" />{{ bannerText }}
            </div>
            <p
              v-if="!run.jobs.length && tab !== 'artifacts'"
              class="card summary"
            >
              {{ t('engine.waiting') }}
            </p>
            <div
              v-if="selectedJob"
              v-show="tab !== 'artifacts'"
              ref="root"
              class="run-workspace"
              :data-layout="layout"
              :data-narrow="narrow"
              :style="{ '--split': split.value + '%' }"
            >
              <PipelineGraph
                v-show="tab === 'overview'"
                :key="run.id"
                ref="pipelineGraph"
                :stages="stages"
                :jobs="orderedJobs"
                :selected="selectedJob.id"
                :writable="retry && play"
                :retry-only="retry"
                :play-only="play"
                :pending="pending !== ''"
                :now="now"
                :storage-key="[session.user?.id, run.project_id, run.id].join(':')"
                @height="graphHeight = $event"
                @select="selectJob"
                @play="actOnJob('play', $event)"
                @retry="actOnJob('retry', $event)"
                @play-group="requestPlayGroup"
              />
              <PipelineJobs
                v-if="tab === 'jobs'"
                id="pipeline-jobs"
                :jobs="orderedJobs"
                :selected="selectedJob.id"
                :writable="retry && play"
                :retry-only="retry"
                :play-only="play"
                :pending="pending !== ''"
                :now="now"
                @select="selectJob"
                @play="actOnJob('play', $event)"
                @retry="actOnJob('retry', $event)"
              />
              <div
                v-if="!narrow && ['bottom', 'side', 'jobs'].includes(layout)"
                class="run-inspector-resize"
                role="separator"
                :aria-orientation="horizontal ? 'horizontal' : 'vertical'"
                :aria-label="t('polish.resizePanels')"
                :aria-valuemin="split.min"
                :aria-valuemax="split.max"
                :aria-valuenow="Math.round(split.value)"
                tabindex="0"
                @keydown="keydown"
                @pointerdown="start"
                @pointermove="move"
                @pointerup="stop"
                @pointercancel="stop"
                @lostpointercapture="stop"
              />
              <div
                v-if="layout === 'closed'"
                class="run-closed"
              >
                <StatusBadge :status="selectedJob.status" />
                <strong>{{ selectedJob.display_name || selectedJob.name }}</strong>
                <AppButton
                  size="sm"
                  @click="prefs.closed = false"
                >
                  {{ t('ux05.expandInspector') }}
                </AppButton>
              </div>
              <JobInspector
                v-show="layout !== 'closed'"
                :key="selectedJob.id"
                :focus-logs="tab === 'logs'"
                :job="selectedJob"
                :project-id="run.project_id"
                :writable="retry && play"
                :retry-only="retry"
                :play-only="play"
                :pending="pending !== ''"
                :now="now"
                @reconcile="reconcile"
                @play="actOnJob('play', $event)"
                @retry="actOnJob('retry', $event)"
              />
            </div>
            <section
              v-if="tab === 'artifacts'"
              class="pipeline-panel pipeline-artifacts"
            >
              <header><h2>{{ t('artifacts.title') }}</h2></header>
              <SkeletonBlock v-if="artifactsLoading" />
              <p
                v-else-if="artifactsError"
                class="alert"
                role="alert"
              >
                {{ artifactsError }}
              </p>
              <p
                v-else-if="!runArtifacts.length"
                class="dashboard-empty"
              >
                {{ t('artifacts.emptyRun') }}
              </p>
              <ul
                v-else
                class="plain-list"
              >
                <li
                  v-for="file in runArtifacts"
                  :key="file.id"
                >
                  <code>{{ file.path }}</code>
                  <a
                    class="btn"
                    data-variant="secondary"
                    :href="`/api/v1/artifacts/${file.id}`"
                  ><AppIcon name="download" />{{ t('artifacts.download') }}</a>
                </li>
              </ul>
            </section>
          </TabsContent>
        </TabsRoot>
      </template>
      <AppModal
        :open="Boolean(confirmAction)"
        :title="t(confirmAction === 'playGroup' ? 'polish.playAllTitle' : confirmAction === 'retry' ? 'engine.retry' : confirmAction === 'rerun' ? 'polish.rerun' : 'engine.cancelTitle')"
        :description="confirmAction === 'playGroup' ? t('polish.playAllBody', { count: confirmGroupIds.length, group: confirmGroupName }) : t(confirmAction === 'retry' || (confirmAction === 'rerun' && run?.status === 'unknown') ? unknownBody : confirmAction === 'rerun' ? 'polish.rerunBody' : 'engine.cancelBody')"
        @update:open="!$event && (confirmAction = undefined)"
      >
        <ul
          v-if="confirmAction === 'playGroup'"
          class="play-targets"
        >
          <li
            v-for="item in orderedJobs.filter(job => confirmGroupIds.includes(job.id))"
            :key="item.id"
          >
            <strong>{{ item.name }}</strong>
            <span>{{ item.environment }}</span>
          </li>
        </ul>
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmAction = undefined"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            :variant="confirmAction === 'rerun' || confirmAction === 'playGroup' ? 'primary' : 'danger'"
            :pending="pending === confirmAction"
            @click="confirmOperation"
          >
            {{ t(confirmAction === 'playGroup' ? 'polish.playAllTitle' : confirmAction === 'retry' ? 'engine.retry' : confirmAction === 'rerun' ? 'polish.rerun' : 'engine.cancel') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>

<style scoped>
.play-report { margin-bottom: 12px; padding: 10px 12px; background: var(--af-surface); border: 1px solid var(--af-border); border-radius: 8px; }
.play-report summary { cursor: pointer; font-weight: 600; }
.play-targets { margin: 8px 0; padding: 0; max-height: min(30vh, 240px); overflow: auto; }
.play-targets li { display: flex; justify-content: space-between; gap: 12px; padding: 6px 0; border-top: 1px solid var(--af-border); overflow-wrap: anywhere; }
.play-targets span { text-align: end; }

.run-inputs, .system-context { margin-block: 0.5rem; overflow-wrap: anywhere; }
.run-inputs summary, .system-context summary { cursor: pointer; }
.run-inputs dl, .system-context dl { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); gap: 0.25rem 1rem; }
</style>
