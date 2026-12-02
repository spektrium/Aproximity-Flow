<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import StatusIcon from '../components/StatusIcon.vue'
import { listRuns, type PipelineRun } from '../api/engine'
import { canManage, listProjects, type Project } from '../api/identity'
import { listRunners, type RunnerRecord } from '../api/runners'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useSystemStore } from '../stores/system'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const workspace = useWorkspaceStore()
const system = useSystemStore()
const { organization, selected } = storeToRefs(workspace)
const days = ref(7)
const loading = ref(false)
const failed = ref(false)
const runnersFailed = ref(false)
const projects = ref<Project[]>([])
const runs = ref<PipelineRun[]>([])
const runners = ref<RunnerRecord[]>([])
const day = 86_400_000
const periodEnd = ref(new Date())
const projectByID = computed(() => new Map(projects.value.map(project => [project.id, project])))
const recent = computed(() => [...runs.value].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)).slice(0, 6))
const online = computed(() => runners.value.filter(runner => runner.status === 'online'))
const slots = computed(() => online.value.filter(runner => !runner.draining).reduce((total, runner) => total + runner.concurrency, 0))
const database = computed(() => system.errorCode ? undefined : system.readiness?.checks.database.status)
const schema = computed(() => system.errorCode ? undefined : system.readiness?.checks.schema.status)
const metrics = computed(() => {
  const done = runs.value.filter(run => ['succeeded', 'failed'].includes(run.status))
  const durations = runs.value.flatMap(run => {
    const duration = elapsedSeconds(run.created_at, run.finished_at)
    return duration === null ? [] : [duration]
  })
  const average = durations.length ? Math.round(durations.reduce((total, duration) => total + duration, 0) / durations.length) : null
  return [
    { label: t('nav.pipelines'), icon: 'pipeline', tone: 'accent', value: failed.value ? '—' : number(runs.value.length) },
    { label: t('dashboard.success'), icon: 'check', tone: 'success', value: done.length ? new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(done.filter(run => run.status === 'succeeded').length / done.length) : '—' },
    { label: t('dashboard.average'), icon: 'clock', tone: 'accent', value: formatDuration(average, locale.value) },
    { label: t('dashboard.activeRunners'), icon: 'runners', tone: 'success', value: runnersFailed.value ? '—' : `${number(online.value.length)} / ${number(runners.value.length)}` },
  ]
})
const activity = computed(() => {
  const first = periodEnd.value.getTime() - (days.value - 1) * day
  const daysByKey = new Map(Array.from({ length: days.value }, (_, index) => {
    const date = new Date(first + index * day)
    return [date.toISOString().slice(0, 10), { date, succeeded: 0, failed: 0, other: 0 }]
  }))
  for (const run of runs.value) {
    const bucket = daysByKey.get(new Date(run.created_at).toISOString().slice(0, 10))
    if (bucket) bucket[run.status === 'succeeded' || run.status === 'failed' ? run.status : 'other']++
  }
  return [...daysByKey.values()]
})
const activityMax = computed(() => Math.max(1, ...activity.value.map(item => item.succeeded + item.failed + item.other)))

onMounted(() => { void system.load() })
let generation = 0
watch([selected, days], async ([id]) => {
  const current = ++generation
  projects.value = []
  runs.value = []
  runners.value = []
  failed.value = false
  runnersFailed.value = false
  if (!id) {
    loading.value = false
    return
  }
  loading.value = true
  const now = new Date()
  const date = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()))
  periodEnd.value = date
  const since = new Date(date.getTime() - (days.value - 1) * day)
  try {
    const [listed, runnerList] = await Promise.allSettled([listProjects(), listRunners(id)])
    if (current !== generation) return
    if (runnerList.status === 'fulfilled' && runnerList.value.status === 200) runners.value = runnerList.value.body.items
    else runnersFailed.value = true
    if (listed.status !== 'fulfilled' || listed.value.status !== 200) throw new Error('projects')
    projects.value = listed.value.body.items.filter(project => project.organization_id === id)
    const result = await Promise.all(projects.value.map(project => listRuns(project.id, since)))
    if (current !== generation) return
    if (result.some(response => response.status !== 200)) throw new Error('runs')
    runs.value = result.flatMap(response => response.body.items)
  } catch {
    if (current === generation) failed.value = true
  } finally {
    if (current === generation) loading.value = false
  }
}, { immediate: true })

function number(value: number) {
  return new Intl.NumberFormat(locale.value).format(value)
}

function dayLabel(date: Date, short = false) {
  return new Intl.DateTimeFormat(locale.value, { timeZone: 'UTC', ...(short ? { weekday: 'short' } : { month: 'short', day: 'numeric' }) }).format(date)
}
</script>

<template>
  <section
    class="dashboard"
    :aria-busy="loading || !workspace.ready"
  >
    <header class="page-head">
      <div>
        <h1>{{ t('dashboard.title') }}</h1>
        <p class="summary">
          {{ t('dashboard.summary') }}
        </p>
      </div>
      <div class="dashboard-actions">
        <label class="period-control">
          <AppIcon name="calendar" />
          <select
            v-model.number="days"
            class="app-control"
            :aria-label="t('dashboard.range')"
          >
            <option :value="7">{{ t('dashboard.period', { days: 7 }) }}</option>
            <option :value="30">{{ t('dashboard.period', { days: 30 }) }}</option>
          </select>
        </label>
        <RouterLink
          v-if="canManage(organization?.role ?? '')"
          class="btn"
          data-variant="primary"
          :to="{ name: 'organization', params: { id: organization?.id }, hash: '#project-name' }"
        >
          <AppIcon name="plus" />{{ t('dashboard.newProject') }}
        </RouterLink>
      </div>
    </header>
    <div
      v-if="workspace.failed"
      class="alert"
      role="alert"
    >
      {{ t('dashboard.workspaceError') }}
      <button
        type="button"
        class="btn"
        data-variant="secondary"
        @click="workspace.load()"
      >
        {{ t('status.refresh') }}
      </button>
    </div>
    <SkeletonBlock v-else-if="loading || !workspace.ready" />
    <div
      v-else-if="!organization"
      class="card dashboard-empty"
    >
      <p>{{ t('dashboard.noWorkspace') }}</p>
      <RouterLink
        class="btn"
        data-variant="primary"
        to="/organizations"
      >{{ t('nav.organizations') }}</RouterLink>
    </div>
    <template v-else>
      <div
        v-if="failed || runnersFailed"
        class="alert"
        role="alert"
      >
        {{ t('dashboard.workspaceError') }}
      </div>
      <div class="dashboard-kpis">
        <article
          v-for="metric in metrics"
          :key="metric.label"
          class="card dashboard-metric"
        >
          <span
            class="metric-icon"
            :data-tone="metric.tone"
          ><AppIcon
            :name="metric.icon"
            :size="19"
          /></span>
          <div>
            <h2>{{ metric.label }}</h2>
            <strong>{{ metric.value }}</strong>
          </div>
        </article>
      </div>
      <div class="dashboard-grid">
        <section class="dashboard-panel">
          <header>
            <h2>{{ t('dashboard.recent') }}</h2><RouterLink to="/pipelines">{{ t('dashboard.viewAll') }} <AppIcon
              name="arrow"
              :size="13"
            /></RouterLink>
          </header>
          <p
            v-if="failed"
            class="dashboard-empty"
          >
            {{ t('dashboard.unavailable') }}
          </p>
          <p
            v-else-if="!recent.length"
            class="dashboard-empty"
          >
            {{ t('engine.empty') }}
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
                    {{ t('engine.project') }}
                  </th>
                  <th scope="col">
                    {{ t('engine.status') }}
                  </th>
                  <th scope="col">
                    {{ t('engine.duration') }}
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
                  <td><RouterLink :to="{ name: 'pipeline', params: { id: run.id } }">#{{ run.number }}</RouterLink></td>
                  <td>{{ projectByID.get(run.project_id)?.name }}</td>
                  <td><StatusBadge :status="run.status" /></td>
                  <td>{{ formatDuration(elapsedSeconds(run.created_at, run.finished_at), locale) }}</td>
                  <td>{{ formatStamp(run.finished_at, locale) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section class="dashboard-panel">
          <header>
            <h2>{{ t('dashboard.health') }}</h2><RouterLink to="/system">{{ t('dashboard.viewDetails') }} <AppIcon
              name="arrow"
              :size="13"
            /></RouterLink>
          </header>
          <dl class="health-list">
            <div><dt><AppIcon name="runners" />{{ t('nav.runners') }}</dt><dd><RouterLink to="/runners">{{ runnersFailed ? t('dashboard.unavailable') : t('dashboard.onlineCount', { online: online.length, total: runners.length }) }}</RouterLink></dd></div>
            <div><dt><AppIcon name="pipeline" />{{ t('dashboard.slots') }}</dt><dd>{{ runnersFailed ? '—' : number(slots) }}</dd></div>
            <div>
              <dt><AppIcon name="database" />{{ t('status.database') }}</dt><dd>
                <StatusBadge
                  v-if="database"
                  :status="database === 'up' ? 'success' : 'failed'"
                  :label="t(`check.${database}`)"
                /><span v-else>—</span>
              </dd>
            </div>
            <div>
              <dt><AppIcon name="box" />{{ t('status.schema') }}</dt><dd>
                <StatusBadge
                  v-if="schema"
                  :status="schema === 'up' ? 'success' : 'failed'"
                  :label="t(`check.${schema}`)"
                /><span v-else>—</span>
              </dd>
            </div>
          </dl>
        </section>
        <section class="dashboard-panel">
          <header>
            <h2>{{ t('nav.projects') }} ({{ projects.length }})</h2><RouterLink to="/projects">{{ t('dashboard.viewAll') }} <AppIcon
              name="arrow"
              :size="13"
            /></RouterLink>
          </header>
          <p
            v-if="!projects.length"
            class="dashboard-empty"
          >
            {{ t('identity.noProjects') }}
          </p>
          <ul
            v-else
            class="dashboard-projects"
          >
            <li
              v-for="project in projects.slice(0, 5)"
              :key="project.id"
            >
              <RouterLink :to="{ name: 'project-settings', params: { id: project.id } }">
                <span class="metric-icon"><AppIcon name="folder" /></span>
                <span><strong>{{ project.name }}</strong><small>{{ project.organization_name }}</small></span>
                <StatusIcon
                  v-if="recent.find(run => run.project_id === project.id)"
                  :status="recent.find(run => run.project_id === project.id)?.status ?? ''"
                />
                <AppIcon
                  v-else
                  name="chevron"
                  :size="14"
                />
              </RouterLink>
            </li>
          </ul>
        </section>
        <section class="dashboard-panel">
          <header><h2>{{ t('dashboard.activity') }}</h2></header>
          <p
            v-if="failed || !runs.length"
            class="dashboard-empty"
          >
            {{ t(failed ? 'dashboard.unavailable' : 'dashboard.noActivity') }}
          </p>
          <template v-else>
            <div class="chart-legend">
              <span
                v-for="state in ['succeeded', 'failed', 'other']"
                :key="state"
                :data-state="state"
              >{{ t(state === 'other' ? 'dashboard.other' : `engine.state.${state}`) }}</span>
            </div>
            <ul class="activity-bars">
              <li
                v-for="item in activity"
                :key="item.date.toISOString()"
              >
                <div
                  class="bar-stack"
                  :title="`${dayLabel(item.date)} · ${item.succeeded} / ${item.failed} / ${item.other}`"
                >
                  <span
                    v-for="state in (['succeeded', 'failed', 'other'] as const)"
                    :key="state"
                    :data-state="state"
                    :style="{ height: `${item[state] / activityMax * 100}%` }"
                  />
                </div>
                <span v-if="days === 7">{{ dayLabel(item.date, true) }}</span>
              </li>
            </ul>
          </template>
        </section>
      </div>
    </template>
  </section>
</template>
