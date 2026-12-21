<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import PageHeader from '../components/PageHeader.vue'
import { getJSON } from '../api/client'
import { type PipelineRun } from '../api/engine'
import { canManage, listProjects, type Project } from '../api/identity'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const workspace = useWorkspaceStore()
const { organization, selected } = storeToRefs(workspace)
const days = ref(7)
const loading = ref(false)
const retry = ref(0)
const projectsFailed = ref(false)
const failed = ref(false)
const projects = ref<Project[]>([])
type DailyRuns = { date: string; succeeded: number; failed: number; other: number; seconds: number; finished: number }
const totals = ref<DailyRuns[]>([])
const runs = ref<(PipelineRun & {project_name?:string})[]>([])
const day = 86_400_000
const periodEnd = ref(new Date())
const projectByID = computed(() => new Map(projects.value.map(project => [project.id, project])))
const recent = computed(() => [...runs.value].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)).slice(0, 6))
const metrics = computed(() => {
  const sum = (key: Exclude<keyof DailyRuns,'date'>) => totals.value.reduce((count,item) => count + item[key],0)
  const done = sum('succeeded') + sum('failed')
  const average = sum('finished') ? Math.round(sum('seconds') / sum('finished')) : null
  return [
    { label: t('nav.pipelines'), icon: 'pipeline', tone: 'accent', value: failed.value ? '—' : number(done + sum('other')) },
    { label: t('dashboard.success'), icon: 'check', tone: 'success', value: done ? new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(sum('succeeded') / done) : '—' },
    { label: t('dashboard.average'), icon: 'clock', tone: 'accent', value: formatDuration(average, locale.value) },
  ]
})
const activity = computed(() => {
  const first = periodEnd.value.getTime() - (days.value - 1) * day
  const daysByKey = new Map(Array.from({ length: days.value }, (_, index) => {
    const date = new Date(first + index * day)
    return [date.toISOString().slice(0, 10), { date, succeeded: 0, failed: 0, other: 0 }]
  }))
  for (const {date,succeeded,failed,other} of totals.value) {
    const bucket = daysByKey.get(date)
    if (bucket) Object.assign(bucket,{succeeded,failed,other})
  }
  return [...daysByKey.values()]
})
const activityMax = computed(() => Math.max(1, ...activity.value.map(item => item.succeeded + item.failed + item.other)))

let generation = 0
watch([selected, days, retry], async ([id]) => {
  const current = ++generation
  projects.value = []
  runs.value = []
  totals.value = []
  failed.value = false
  projectsFailed.value = false
  if (!id) {
    loading.value = false
    return
  }
  loading.value = true
  const now = new Date()
  const date = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate()))
  periodEnd.value = date
  try {
    const [listed, history] = await Promise.allSettled([
      listProjects(),
      getJSON<{ items: PipelineRun[]; activity?: DailyRuns[] }>(`/api/v1/organizations/${id}/pipelines?days=${days.value}`),
    ])
    if (current !== generation) return
    if (listed.status === 'fulfilled' && listed.value.status === 200 && Array.isArray(listed.value.body.items)) {
      projects.value = listed.value.body.items.filter(project => project.organization_id === id)
    } else projectsFailed.value = true
    if (history.status === 'rejected' || history.value.status !== 200) throw new Error('runs')
    const result = history.value
    if (!Array.isArray(result.body.items) || (result.body.items.length && !result.body.activity?.length)) throw new Error('activity')
    runs.value = result.body.items
    totals.value = result.body.activity ?? []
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
function barLabel(item: typeof activity.value[number]) {
  return [dayLabel(item.date), ...(['succeeded','failed','other'] as const).map(state =>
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
      :summary="organization?.name || t('dashboard.summary')"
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
        v-if="canManage(organization?.role ?? '')"
        class="btn"
        data-variant="primary"
        :to="{ name: 'organization', params: { id: organization?.id }, hash: '#project-name' }"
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
            <small
              v-if="metric.icon === 'check'"
              class="caption"
            >{{ t('ux.rate') }}</small>
          </div>
        </article>
      </div>
      <div class="dashboard-grid">
        <section class="dashboard-panel dashboard-chart">
          <header><h2>{{ t('dashboard.activity') }}</h2><span class="caption">{{ t('ux.period') }} · {{ dayLabel(activity[0]!.date) }} – {{ dayLabel(periodEnd) }}</span></header>
          <p
            v-if="failed || !totals.length"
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
          </template>
        </section>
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
                  <td><RouterLink :to="{ name: 'pipeline', params: { id: run.id } }">#{{ run.number }} {{ run.name }}</RouterLink><small v-if="run.ref || run.sha">{{ run.ref }} {{ run.sha?.slice(0,8) }}</small></td>
                  <td>{{ projectByID.get(run.project_id)?.name || run.project_name || '—' }}</td>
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
            <h2>{{ t('nav.projects') }} ({{ projectsFailed ? '—' : projects.length }})</h2><RouterLink to="/projects">{{ t('dashboard.viewAll') }} <AppIcon
              name="arrow"
              :size="13"
            /></RouterLink>
          </header>
          <p
            v-if="!projects.length"
            class="dashboard-empty"
          >
            {{ t(projectsFailed ? 'dashboard.unavailable' : 'identity.noProjects') }}
          </p>
          <ul
            v-else
            class="dashboard-projects"
          >
            <li
              v-for="project in projects.slice(0, 5)"
              :key="project.id"
            >
              <RouterLink :to="{ name: 'project', params: { id: project.id } }">
                <span class="metric-icon"><AppIcon name="folder" /></span>
                <span><strong>{{ project.name }}</strong><small>{{ project.organization_name }}</small></span>
                <AppIcon
                  name="chevron"
                  :size="14"
                />
              </RouterLink>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </section>
</template>
