<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import { cancelRun, getRun, playJob, retryJob, type JobRun, type PipelineRun } from '../api/engine'
import { apiCode, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const columnWidth = 176
const columnGap = 56
const cardPitch = 70
const headerHeight = 28

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const run = ref<PipelineRun | null>(null)
const projects = ref<Project[]>([])
const pending = ref('')
const error = ref('')
const missing = ref(false)
const confirmCancel = ref(false)
const selected = ref('')
const tab = ref<'overview' | 'jobs' | 'logs' | 'artifacts'>('overview')
let timer = 0

const stages = computed(() => orderStages(run.value?.jobs ?? []))
const orderedJobs = computed(() => {
  const rank = new Map(stages.value.map((stage, index) => [stage, index]))
  return [...(run.value?.jobs ?? [])].sort((left, right) => (rank.get(left.stage) ?? 0) - (rank.get(right.stage) ?? 0) || left.name.localeCompare(right.name))
})
const selectedJob = computed(() => run.value?.jobs.find((job) => job.id === selected.value) ?? null)
const terminal = computed(() => ['succeeded', 'failed', 'canceled'].includes(run.value?.status ?? ''))
const manualCount = computed(() => run.value?.jobs.filter((job) => job.status === 'manual').length ?? 0)
const project = computed(() => projects.value.find((item) => item.id === run.value?.project_id))

const layout = computed(() => {
  const jobs = run.value?.jobs ?? []
  const positions = new Map<string, { x: number; y: number; w: number; h: number }>()
  let height = 120
  stages.value.forEach((stage, stageIndex) => {
    jobsFor(stage).forEach((job, jobIndex) => {
      const box = { x: stageIndex * (columnWidth + columnGap), y: headerHeight + jobIndex * cardPitch, w: columnWidth, h: 58 }
      positions.set(job.name, box)
      height = Math.max(height, box.y + box.h + 16)
    })
  })
  const edges: string[] = []
  for (const job of jobs) {
    const target = positions.get(job.name)
    if (!target) continue
    for (const need of job.needs) {
      const source = positions.get(need)
      if (!source) continue
      const x1 = source.x + source.w
      const y1 = source.y + source.h / 2
      const x2 = target.x
      const y2 = target.y + target.h / 2
      const bend = Math.max(16, (x2 - x1) / 2)
      edges.push(`M ${x1} ${y1} C ${x1 + bend} ${y1}, ${x2 - bend} ${y2}, ${x2} ${y2}`)
    }
  }
  return { edges, width: Math.max(columnWidth, stages.value.length * (columnWidth + columnGap) - columnGap), height }
})

onMounted(() => {
  void listProjects().then((listed) => {
    if (listed.status === 200 && Array.isArray(listed.body?.items)) projects.value = listed.body.items
  })
  void refresh()
  timer = window.setInterval(() => {
    const status = run.value?.status
    if (status === 'queued' || status === 'running' || status === 'blocked') void refresh()
  }, 2000)
})

onUnmounted(() => window.clearInterval(timer))

async function refresh() {
  error.value = ''
  missing.value = false
  const result = await getRun(String(route.params.id))
  if (result.status === 404) {
    missing.value = true
    return
  }
  if (result.status !== 200 || !result.body?.id) {
    error.value = errorText(apiCode(result.body) || 'unknown')
    return
  }
  run.value = result.body
  if (!selected.value && result.body.jobs[0]) selected.value = result.body.jobs[0].id
  if (selected.value && !result.body.jobs.some((job) => job.id === selected.value) && result.body.jobs[0]) {
    selected.value = result.body.jobs[0].id
  }
}

async function cancel() {
  if (pending.value || !run.value) return
  pending.value = 'cancel'
  confirmCancel.value = false
  try {
    const result = await cancelRun(csrf.value, run.value.id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function act(kind: 'retry' | 'play', id: string) {
  if (pending.value) return
  pending.value = id
  try {
    const result = kind === 'retry' ? await retryJob(csrf.value, id) : await playJob(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function jobsFor(stage: string) {
  return run.value?.jobs.filter((job) => job.stage === stage) ?? []
}

function stamp(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleString()
}

function duration(item: PipelineRun) {
  if (!item.finished_at) return ''
  const ms = new Date(item.finished_at).getTime() - new Date(item.created_at).getTime()
  if (!Number.isFinite(ms) || ms < 0) return ''
  const seconds = Math.round(ms / 1000)
  const minutes = Math.floor(seconds / 60)
  return minutes > 0 ? `${minutes}m ${seconds % 60}s` : `${seconds}s`
}

function canRetry(job: JobRun) {
  return job.status === 'failed' || job.status === 'unknown' || job.status === 'canceled'
}

function orderStages(jobs: JobRun[]) {
  const names: string[] = []
  for (const job of jobs) {
    if (!names.includes(job.stage)) names.push(job.stage)
  }
  const incoming = new Map(names.map((name) => [name, 0]))
  const next = new Map(names.map((name) => [name, new Set<string>()]))
  const byName = new Map(jobs.map((job) => [job.name, job]))
  for (const job of jobs) {
    for (const need of job.needs) {
      const source = byName.get(need)
      if (!source || source.stage === job.stage) continue
      const edges = next.get(source.stage)
      if (!edges || edges.has(job.stage)) continue
      edges.add(job.stage)
      incoming.set(job.stage, (incoming.get(job.stage) ?? 0) + 1)
    }
  }
  const ready = names.filter((name) => incoming.get(name) === 0)
  const ordered: string[] = []
  while (ready.length) {
    const name = ready.shift()
    if (!name) break
    ordered.push(name)
    for (const dest of next.get(name) ?? []) {
      const count = (incoming.get(dest) ?? 1) - 1
      incoming.set(dest, count)
      if (count === 0) ready.push(dest)
    }
  }
  return ordered.length === names.length ? ordered : names
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== ''">
      <p
        v-if="missing"
        class="summary"
      >
        {{ t('engine.missing') }}
      </p>
      <p
        v-else-if="!run && !error"
        class="summary"
      >
        {{ t('git.loading') }}
      </p>
      <template v-else-if="run">
        <header class="run-head">
          <ol class="crumbs">
            <li>{{ project ? `${project.organization_name} / ${project.name}` : t('shell.workspace') }}</li>
            <li>{{ t('nav.pipelines') }}</li>
            <li aria-current="page">
              #{{ run.number }}
            </li>
          </ol>
          <div class="run-title">
            <span
              class="status-dot"
              :data-status="run.status"
              aria-hidden="true"
            />
            <h1>{{ t('engine.runNumber', { number: run.number }) }}</h1>
            <div class="run-actions">
              <AppButton
                v-if="selectedJob && canRetry(selectedJob)"
                variant="secondary"
                :pending="pending === selectedJob.id"
                @click="act('retry', selectedJob.id)"
              >
                {{ t('engine.retry') }}
              </AppButton>
              <AppButton
                variant="danger"
                :disabled="terminal"
                @click="confirmCancel = true"
              >
                {{ t('engine.cancel') }}
              </AppButton>
            </div>
          </div>
          <p class="run-meta">
            <span>{{ t(`engine.state.${run.status}`) }}</span>
            <span>{{ t('engine.started') }} {{ stamp(run.created_at) }}</span>
            <span v-if="run.finished_at">{{ t('engine.finished') }} {{ stamp(run.finished_at) }}</span>
            <span v-if="duration(run)">{{ t('engine.duration') }} {{ duration(run) }}</span>
          </p>
        </header>
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <div
          class="tabs"
          role="tablist"
        >
          <button
            type="button"
            role="tab"
            :aria-selected="tab === 'overview'"
            @click="tab = 'overview'"
          >
            {{ t('engine.overview') }}
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="tab === 'jobs'"
            @click="tab = 'jobs'"
          >
            {{ t('engine.jobs') }} {{ run.jobs.length }}
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="tab === 'logs'"
            @click="tab = 'logs'"
          >
            {{ t('engine.logs') }}
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="tab === 'artifacts'"
            @click="tab = 'artifacts'"
          >
            {{ t('engine.artifacts') }}
          </button>
        </div>
        <div
          class="status-banner"
          :data-status="run.status"
        >
          <div>
            <p>{{ t(`engine.banner.${run.status}`) }}</p>
            <p class="caption">
              {{ t('engine.jobs') }} {{ run.jobs.length }}
              <template v-if="manualCount">
                · {{ t('engine.play') }} {{ manualCount }}
              </template>
            </p>
          </div>
        </div>
        <template v-if="tab === 'overview'">
          <div
            v-if="!run.jobs.length"
            class="summary"
          >
            {{ t('engine.waiting') }}
          </div>
          <div
            v-else
            class="dag-surface"
          >
            <div
              class="dag-board"
              :style="{ position: 'relative', width: `${layout.width}px`, minHeight: `${layout.height}px` }"
            >
              <svg
                class="dag-edges"
                :viewBox="`0 0 ${layout.width} ${layout.height}`"
                :width="layout.width"
                :height="layout.height"
                aria-hidden="true"
              >
                <path
                  v-for="(edge, index) in layout.edges"
                  :key="index"
                  :d="edge"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.5"
                  opacity="0.55"
                />
              </svg>
              <div class="dag-columns">
                <section
                  v-for="stage in stages"
                  :key="stage"
                  class="dag-stage"
                >
                  <h2>{{ stage }}</h2>
                  <article
                    v-for="job in jobsFor(stage)"
                    :key="job.id"
                    class="job-card"
                    :data-selected="job.id === selected"
                    @click="selected = job.id"
                  >
                    <strong>{{ job.name }}</strong>
                    <p class="caption">
                      {{ t(`engine.state.${job.status}`) }}
                      <template v-if="job.manual">
                        · {{ t('engine.state.manual') }}
                      </template>
                    </p>
                    <button
                      v-if="job.manual"
                      type="button"
                      class="job-play"
                      :disabled="job.status !== 'manual' || pending !== ''"
                      :title="job.status === 'manual' ? t('engine.play') : t('engine.waiting')"
                      :aria-label="t('engine.play')"
                      @click.stop="job.status === 'manual' && act('play', job.id)"
                    >
                      ▶
                    </button>
                  </article>
                </section>
              </div>
            </div>
          </div>
          <div class="inspect">
            <div class="job-menu">
              <button
                v-for="job in orderedJobs"
                :key="job.id"
                type="button"
                class="job-row"
                :data-selected="job.id === selected"
                @click="selected = job.id"
              >
                <span
                  class="status-dot"
                  :data-status="job.status"
                  aria-hidden="true"
                />
                <span>{{ job.name }}</span>
              </button>
            </div>
            <div
              v-if="selectedJob"
              class="inspector"
            >
              <header class="run-title">
                <h2>{{ selectedJob.name }}</h2>
                <span class="caption">{{ t(`engine.state.${selectedJob.status}`) }} · {{ selectedJob.stage }}</span>
                <AppButton
                  v-if="selectedJob.status === 'manual'"
                  :pending="pending === selectedJob.id"
                  @click="act('play', selectedJob.id)"
                >
                  {{ t('engine.play') }}
                </AppButton>
                <AppButton
                  v-if="canRetry(selectedJob)"
                  variant="secondary"
                  :pending="pending === selectedJob.id"
                  @click="act('retry', selectedJob.id)"
                >
                  {{ t('engine.retry') }}
                </AppButton>
              </header>
              <p class="caption">
                {{ t('engine.needs') }}: {{ selectedJob.needs.length ? selectedJob.needs.join(', ') : t('compiler.noNeeds') }}
              </p>
              <LogPanel :attempts="selectedJob.attempts" />
            </div>
          </div>
        </template>
        <table
          v-else-if="tab === 'jobs'"
          class="job-table"
        >
          <thead>
            <tr>
              <th>{{ t('engine.status') }}</th>
              <th>{{ t('engine.jobs') }}</th>
              <th>{{ t('engine.stage') }}</th>
              <th>{{ t('engine.needs') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="job in orderedJobs"
              :key="job.id"
            >
              <td>{{ t(`engine.state.${job.status}`) }}</td>
              <td>{{ job.name }}</td>
              <td>{{ job.stage }}</td>
              <td>{{ job.needs.join(', ') }}</td>
              <td>
                <AppButton
                  v-if="job.status === 'manual'"
                  :pending="pending === job.id"
                  @click="act('play', job.id)"
                >
                  {{ t('engine.play') }}
                </AppButton>
                <AppButton
                  v-if="canRetry(job)"
                  variant="secondary"
                  :pending="pending === job.id"
                  @click="act('retry', job.id)"
                >
                  {{ t('engine.retry') }}
                </AppButton>
              </td>
            </tr>
          </tbody>
        </table>
        <section
          v-else-if="tab === 'artifacts'"
          class="panel"
        >
          <p class="summary">
            {{ t('artifacts.summary') }}
          </p>
          <RouterLink to="/artifacts">
            {{ t('artifacts.title') }}
          </RouterLink>
        </section>
        <LogPanel
          v-else-if="selectedJob"
          :attempts="selectedJob.attempts"
        />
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
            @click="cancel"
          >
            {{ t('engine.cancel') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
