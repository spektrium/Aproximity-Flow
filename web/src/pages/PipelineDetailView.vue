<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppIcon from '../components/AppIcon.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import PipelineGraph from '../components/PipelineGraph.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import StatusIcon from '../components/StatusIcon.vue'
import { listArtifacts, type ArtifactFile } from '../api/artifacts'
import { cancelRun, getRun, playJob, retryJob, type JobRun, type PipelineRun } from '../api/engine'
import { apiCode, canManage, getProject, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const toasts = useToasts()
const run = ref<PipelineRun>()
const project = ref<Project>()
const pending = ref('')
const error = ref('')
const loadError = ref('')
const missing = ref(false)
const confirmCancel = ref(false)
const artifacts = ref<ArtifactFile[]>([])
const artifactsLoading = ref(false)
const artifactsError = ref('')
const tabs = ['overview', 'jobs', 'logs', 'artifacts'] as const
const tab = computed(() => tabs.find(item => item === route.query.tab) ?? 'overview')
const selectedJob = computed(() => orderedJobs.value.find(job => job.id === route.query.job) ?? orderedJobs.value[0])
const latestAttempt = computed(() => selectedJob.value?.attempts.at(-1))
const runArtifacts = computed(() => {
  const jobIDs = new Set(run.value?.jobs.map(job => job.id))
  return artifacts.value.filter(artifact => jobIDs.has(artifact.job_id))
})
const writable = computed(() => Boolean(project.value && (canManage(project.value.role) || project.value.role === 'write')))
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
let generation = 0
let timer: number | undefined
let artifactGeneration = 0

watch([() => route.params.id, () => session.user?.id], ([id, userID]) => {
  generation++
  window.clearTimeout(timer)
  run.value = undefined
  project.value = undefined
  error.value = ''
  loadError.value = ''
  pending.value = ''
  missing.value = false
  confirmCancel.value = false
  if (typeof id === 'string' && userID) void refresh(id, generation)
}, { immediate: true })

watch([() => run.value?.project_id, tab], ([projectID, activeTab]) => {
  artifactGeneration++
  artifacts.value = []
  artifactsError.value = ''
  artifactsLoading.value = false
  if (projectID && activeTab === 'artifacts') void loadArtifacts(projectID, artifactGeneration)
})

onUnmounted(() => {
  generation++
  artifactGeneration++
  window.clearTimeout(timer)
})

async function refresh(id: string, current: number) {
  window.clearTimeout(timer)
  try {
    const result = await getRun(id)
    if (current !== generation) return
    if (result.status === 404) {
      run.value = undefined
      missing.value = true
      return
    }
    if (result.status !== 200 || !result.body?.id) {
      loadError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    run.value = result.body
    missing.value = false
    loadError.value = ''
    if (project.value?.id !== result.body.project_id) {
      const details = await getProject(result.body.project_id)
      if (current === generation && details.status === 200) project.value = details.body.project
    }
  } catch {
    if (current === generation) loadError.value = errorText('network')
  } finally {
    if (current === generation && ['created', 'queued', 'running', 'blocked'].includes(run.value?.status ?? '')) {
      timer = window.setTimeout(() => { if (!pending.value) void refresh(id, current) }, 2000)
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
  void router.replace({ query: { ...route.query, job: id, tab: showLog ? 'logs' : route.query.tab } })
}
function canRetry(job: JobRun) {
  return ['failed', 'unknown', 'canceled'].includes(job.status)
}
async function act(kind: 'retry' | 'play' | 'cancel', job?: JobRun) {
  if (pending.value || !run.value || !writable.value || (kind === 'cancel' ? !cancelable.value : !job)) return
  const id = run.value.id
  const current = ++generation
  window.clearTimeout(timer)
  pending.value = job?.id ?? 'cancel'
  confirmCancel.value = false
  error.value = ''
  try {
    const result = kind === 'cancel' ? await cancelRun(session.csrf, id)
      : kind === 'retry' ? await retryJob(session.csrf, job!.id) : await playJob(session.csrf, job!.id)
    if (current !== generation) return
    if (result.status === 204) toasts.push('success', t('redesign.actionDone'))
    else error.value = errorText(apiCode(result.body) || 'unknown')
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
      <SkeletonBlock v-if="!run && !missing && !loadError" />
      <template v-if="run">
        <header class="pipeline-header">
          <nav :aria-label="t('shell.breadcrumb')">
            <ol class="crumbs">
              <li><RouterLink to="/projects">{{ t('nav.projects') }}</RouterLink></li>
              <li v-if="project">
                <RouterLink :to="{ name: 'project-settings', params: { id: project.id } }">{{ project.name }}</RouterLink>
              </li>
              <li><RouterLink :to="{ name: 'pipelines', query: { project: run.project_id } }">{{ t('nav.pipelines') }}</RouterLink></li>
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
                  v-if="run.sha"
                  class="metadata-chip mono"
                  :title="run.sha"
                ><AppIcon
                  name="code"
                  :size="13"
                />{{ run.sha.slice(0, 8) }}</span>
                <span><AppIcon
                  name="clock"
                  :size="13"
                />{{ formatStamp(run.created_at, locale) }}</span>
                <span v-if="run.finished_at">{{ formatDuration(elapsedSeconds(run.created_at, run.finished_at), locale) }}</span>
              </div>
            </div>
            <div
              v-if="writable"
              class="run-actions"
            >
              <AppButton
                v-if="selectedJob && canRetry(selectedJob)"
                variant="secondary"
                :disabled="pending !== ''"
                @click="act('retry', selectedJob)"
              >
                <AppIcon name="refresh" />{{ t('engine.retry') }}
              </AppButton>
              <AppButton
                variant="secondary"
                :disabled="!cancelable || pending !== ''"
                @click="confirmCancel = true"
              >
                <AppIcon name="slash" />{{ t('engine.cancel') }}
              </AppButton>
            </div>
          </div>
        </header>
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
          </TabsList>
          <TabsContent
            :key="tab"
            :value="tab"
          >
            <div
              v-if="criticalBanner"
              class="pipeline-banner"
              :data-status="run.status"
            >
              <StatusIcon :status="run.status" />{{ t(`engine.banner.${run.status}`) }}
            </div>
            <PipelineGraph
              v-if="tab === 'overview' && run.jobs.length"
              :stages="stages"
              :jobs="orderedJobs"
              :selected="selectedJob?.id ?? ''"
              :writable="writable"
              :pending="pending !== ''"
              @select="selectJob"
              @play="id => act('play', orderedJobs.find(job => job.id === id))"
            />
            <p
              v-if="!run.jobs.length && tab !== 'artifacts'"
              class="card summary"
            >
              {{ t('engine.waiting') }}
            </p>
            <div
              v-else-if="(tab === 'overview' || tab === 'logs') && selectedJob"
              class="pipeline-inspect"
            >
              <section class="pipeline-panel">
                <header><h2>{{ t('engine.jobs') }} <span class="tab-count">{{ run.jobs.length }}</span></h2></header>
                <div class="pipeline-job-list">
                  <button
                    v-for="job in orderedJobs"
                    :key="job.id"
                    type="button"
                    class="pipeline-job-row"
                    :aria-pressed="job.id === selectedJob.id"
                    :title="t(`engine.state.${job.status}`)"
                    @click="selectJob(job.id)"
                  >
                    <StatusIcon :status="job.status" />
                    <span>{{ job.name }}</span>
                    <small v-if="job.status === 'manual'">{{ t('engine.state.manual') }}</small>
                    <small v-else>{{ formatDuration(elapsedSeconds(job.attempts.at(-1)?.created_at, job.attempts.at(-1)?.finished_at), locale) }}</small>
                  </button>
                </div>
              </section>
              <section class="pipeline-panel job-inspector">
                <header>
                  <h2><StatusIcon :status="selectedJob.status" />{{ selectedJob.name }}</h2>
                  <StatusBadge :status="selectedJob.status" />
                  <span
                    v-if="latestAttempt?.runner"
                    class="caption inspector-runner"
                  >{{ t('redesign.runner') }} · {{ latestAttempt.runner }}</span>
                  <AppButton
                    v-if="writable && selectedJob.status === 'manual'"
                    :disabled="pending !== ''"
                    @click="act('play', selectedJob)"
                  >
                    <AppIcon name="play" />{{ t('engine.play') }}
                  </AppButton>
                  <RouterLink
                    class="icon-button"
                    :to="{ name: 'job', params: { id: selectedJob.id } }"
                    :aria-label="t('redesign.openJob')"
                    :title="t('redesign.openJob')"
                  ><AppIcon name="chevron" /></RouterLink>
                </header>
                <LogPanel
                  :key="selectedJob.id"
                  :attempts="selectedJob.attempts"
                />
              </section>
            </div>
            <div
              v-else-if="tab === 'jobs'"
              class="table-wrap pipeline-panel"
            >
              <table>
                <thead>
                  <tr>
                    <th scope="col">
                      {{ t('redesign.jobName') }}
                    </th><th scope="col">
                      {{ t('engine.stage') }}
                    </th><th scope="col">
                      {{ t('engine.duration') }}
                    </th><th scope="col">
                      {{ t('engine.status') }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="job in orderedJobs"
                    :key="job.id"
                  >
                    <td>
                      <button
                        type="button"
                        class="link-button"
                        @click="selectJob(job.id, true)"
                      >
                        {{ job.name }}
                      </button>
                    </td>
                    <td>{{ job.stage }}</td>
                    <td>{{ formatDuration(elapsedSeconds(job.attempts.at(-1)?.created_at, job.attempts.at(-1)?.finished_at), locale) }}</td>
                    <td><StatusBadge :status="job.status" /></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <section
              v-else-if="tab === 'artifacts'"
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
        :open="confirmCancel"
        :title="t('engine.cancelTitle')"
        :description="t('engine.cancelBody')"
        @update:open="confirmCancel = $event"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmCancel = false"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending === 'cancel'"
            @click="act('cancel')"
          >
            {{ t('engine.cancel') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
