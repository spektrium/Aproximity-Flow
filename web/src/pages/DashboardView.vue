<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import PageHeader from '../components/PageHeader.vue'
import { listAccessibleHistory, duplicateProjectNames, type DailyRuns, type HistoryRun } from '../api/history'
import { listProjects, type Project } from '../api/identity'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const workspace = useWorkspaceStore()
const days = ref(7)
const loading = ref(false)
const retry = ref(0)
const projectsFailed = ref(false)
const failed = ref(false)
const projects = ref<Project[]>([])
const totals = ref<DailyRuns[]>([])
const runs = ref<HistoryRun[]>([])
const day = 86_400_000
const periodEnd = ref(new Date())
const projectByID = computed(() => new Map(projects.value.map(project => [project.id, project])))
const duplicates = computed(() => duplicateProjectNames(projects.value))
const recent = computed(() => [...runs.value].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)).slice(0, 8))
const active = computed(() => runs.value.filter(run => ['created', 'queued', 'running', 'blocked', 'pending', 'leased'].includes(run.status)))
const attention = computed(() => runs.value.filter(run => ['failed', 'manual', 'blocked'].includes(run.status)).slice(0, 8))
const metrics = computed(() => {
  const sum = (key: Exclude<keyof DailyRuns, 'date'>) => totals.value.reduce((count, item) => count + item[key], 0)
  const done = sum('succeeded') + sum('failed')
  return [
    { label: t('ux05.attention'), icon: 'clock', tone: 'warning', value: failed.value ? '—' : String(attention.value.length) },
    { label: t('dashboard.filters.running'), icon: 'pipeline', tone: 'accent', value: failed.value ? '—' : String(active.value.length) },
    { label: t('dashboard.success'), icon: 'check', tone: 'success', value: done ? new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(sum('succeeded') / done) : '—' },
  ]
})
const activity = computed(() => {
  const first = periodEnd.value.getTime() - (days.value - 1) * day
  const daysByKey = new Map(Array.from({ length: days.value }, (_, index) => {
    const date = new Date(first + index * day)
    return [date.toISOString().slice(0, 10), { date, succeeded: 0, failed: 0, other: 0 }]
  }))
  for (const { date, succeeded, failed, other } of totals.value) {
    const bucket = daysByKey.get(date)
    if (bucket) Object.assign(bucket, { succeeded, failed, other })
  }
  return [...daysByKey.values()]
})
const activityMax = computed(() => Math.max(1, ...activity.value.map(item => item.succeeded + item.failed + item.other)))
const hasActivity = computed(() => totals.value.some(item => item.succeeded + item.failed + item.other > 0))
const createTarget = computed(() => workspace.unambiguousManageable())

let generation = 0
watch([() => workspace.ready, () => workspace.organizations.map(item => item.id).join(), days, retry], async ([ready]) => {
  const current = ++generation
  projects.value = []
  runs.value = []
  totals.value = []
  failed.value = false
  projectsFailed.value = false
  if (!ready) return
  loading.value = true
  const now = new Date()
  const date = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()))
  periodEnd.value = date
  try {
    const listed = await listProjects()
    if (current !== generation) return
    if (listed.status === 200 && Array.isArray(listed.body.items)) projects.value = listed.body.items
    else projectsFailed.value = true
    const orgIDs = [...new Set(projects.value.map(project => project.organization_id))]
    if (!orgIDs.length) {
      loading.value = false
      return
    }
    const params = new URLSearchParams({ days: String(days.value) })
    const history = await listAccessibleHistory(orgIDs, params)
    if (current !== generation) return
    if (history.status !== 200) throw new Error('runs')
    runs.value = history.items
    totals.value = history.activity
  } catch {
    if (current === generation) failed.value = true
  } finally {
    if (current === generation) loading.value = false
  }
}, { immediate: true })

function projectLabel(project?: Project, fallback?: string) {
  if (!project) return fallback || '—'
  return duplicates.value.has(project.name) || workspace.multiple ? `${project.name} · ${project.organization_name}` : project.name
}
function canAct(run: HistoryRun) {
  const project = projectByID.value.get(run.project_id)
  if (!project) return false
  if (run.status === 'failed') return project.permissions?.includes('pipeline.retry') === true
  if (run.status === 'manual' || run.status === 'blocked') return project.permissions?.includes('job.manual.run') === true || project.permissions?.includes('environment.approve') === true
  return false
}
function dayLabel(date: Date, short = false) {
  return new Intl.DateTimeFormat(locale.value, { timeZone: 'UTC', ...(short ? { weekday: 'short' } : { month: 'short', day: 'numeric' }) }).format(date)
}
function barLabel(item: typeof activity.value[number]) {
  return [dayLabel(item.date), ...(['succeeded', 'failed', 'other'] as const).map(state =>
    t(state === 'other' ? 'dashboard.other' : 'engine.state.' + state) + ' ' + item[state])].join(' · ')
}
</script>

<template>
  <section
    class="dashboard"
    :aria-busy="loading || !workspace.ready"
  >
    <PageHeader
      :title="t('dashboard.title')"
      :summary="t('dashboard.summary')"
    >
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
        v-if="createTarget"
        class="btn"
        data-variant="primary"
        :to="{ name: 'organization', params: { id: createTarget.id }, hash: '#project-name' }"
      >
        <AppIcon name="plus" />{{ t('dashboard.newProject') }}
      </RouterLink>
      <RouterLink
        v-else-if="workspace.manageable.length > 1"
        class="btn"
        data-variant="primary"
        to="/projects"
      >
        <AppIcon name="plus" />{{ t('dashboard.newProject') }}
      </RouterLink>
    </PageHeader>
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
      v-else-if="!projects.length && !projectsFailed"
      class="card dashboard-empty"
    >
      <p>{{ t('ux05.noProjects') }}</p>
    </div>
    <template v-else>
      <div
        v-if="failed || projectsFailed"
        class="alert"
        role="alert"
      >
        {{ t('dashboard.workspaceError') }}
        <button
          type="button"
          class="btn"
          @click="retry++"
        >
          {{ t('status.refresh') }}
        </button>
      </div>
      <div class="dashboard-kpis dashboard-kpis-compact">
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
            <small
              v-if="metric.icon === 'check'"
              class="caption"
            >{{ t('ux.rate') }}</small>
          </div>
        </article>
      </div>
      <section class="dashboard-panel">
        <header>
          <h2>{{ t('ux05.attention') }}</h2>
          <RouterLink to="/pipelines?status=failed">{{ t('dashboard.viewAll') }}</RouterLink>
        </header>
        <p
          v-if="!attention.length"
          class="dashboard-empty"
        >
          {{ t('ux05.attentionEmpty') }}
        </p>
        <ul
          v-else
          class="attention-list"
        >
          <li
            v-for="run in attention"
            :key="run.id"
          >
            <RouterLink :to="{ name: 'pipeline', params: { id: run.id }, query: { project: run.project_id } }">
              #{{ run.number }} {{ run.name }}
            </RouterLink>
            <span>{{ projectLabel(projectByID.get(run.project_id), run.project_name) }}</span>
            <StatusBadge :status="run.status" />
            <small>{{ canAct(run) ? t('ux05.canAct') : t('ux05.viewOnly') }}</small>
          </li>
        </ul>
      </section>
      <div class="dashboard-grid">
        <section class="dashboard-panel">
          <header>
            <h2>{{ t('dashboard.recent') }}</h2>
            <RouterLink to="/pipelines">{{ t('dashboard.viewAll') }} <AppIcon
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
                  <td>
                    <RouterLink :to="{ name: 'pipeline', params: { id: run.id }, query: { project: run.project_id } }">#{{ run.number }} {{ run.name }}</RouterLink>
                    <small v-if="run.ref || run.sha">{{ run.ref }} {{ run.sha?.slice(0, 8) }}</small>
                  </td>
                  <td>{{ projectLabel(projectByID.get(run.project_id), run.project_name) }}</td>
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
            <h2>{{ t('nav.projects') }} ({{ projectsFailed ? '—' : projects.length }})</h2>
            <RouterLink to="/projects">{{ t('dashboard.viewAll') }}</RouterLink>
          </header>
          <ul
            v-if="projects.length"
            class="dashboard-projects"
          >
            <li
              v-for="project in projects.slice(0, 6)"
              :key="project.id"
            >
              <RouterLink :to="{ name: 'project', params: { id: project.id } }">
                <span class="metric-icon"><AppIcon name="folder" /></span>
                <span><strong>{{ project.name }}</strong><small v-if="duplicates.has(project.name) || workspace.multiple">{{ project.organization_name }}</small></span>
                <AppIcon
                  name="chevron"
                  :size="14"
                />
              </RouterLink>
            </li>
          </ul>
        </section>
        <section
          v-if="hasActivity"
          class="dashboard-panel dashboard-chart dashboard-chart-compact"
        >
          <header>
            <h2>{{ t('dashboard.activity') }}</h2>
            <span class="caption">{{ t('ux.period') }} · {{ dayLabel(activity[0]!.date) }} – {{ dayLabel(periodEnd) }}</span>
          </header>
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
              <strong>{{ item.succeeded + item.failed + item.other }}</strong>
              <div
                class="bar-stack"
                tabindex="0"
                role="img"
                :aria-label="barLabel(item)"
                :title="barLabel(item)"
              >
                <span
                  v-for="state in (['succeeded', 'failed', 'other'] as const)"
                  :key="state"
                  :data-state="state"
                  :style="{ height: `${item[state] / activityMax * 100}%` }"
                />
              </div>
              <span>{{ days === 7 ? dayLabel(item.date, true) : item.date.getUTCDate() }}</span>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </section>
</template>
