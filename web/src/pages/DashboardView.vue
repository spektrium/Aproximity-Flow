<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import AppSelect from '../components/AppSelect.vue'
import DashboardState from '../components/DashboardState.vue'
import { useDashboard } from '../composables/dashboard'
import StatusBadge from '../components/StatusBadge.vue'
import PageHeader from '../components/PageHeader.vue'
import { duplicateProjectNames, type AttentionItem, type DailyRuns, type HistoryRun } from '../api/history'
import { type Project } from '../api/identity'
import { elapsedSeconds, formatDuration, formatStamp } from '../composables/runTime'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const workspace = useWorkspaceStore()
const days = ref(7)
const day = 86_400_000
const { projects, recent, totals, periodEnd, attention, attentionTotal, activeTotal, state, refresh, load } = useDashboard(days)
const latest = computed(() => {
  const map = new Map<string, HistoryRun>()
  for (const run of recent.value) if (!map.has(run.project_id)) map.set(run.project_id, run)
  return map
})
const projectByID = computed(() => new Map(projects.value.map(project => [project.id, project])))
const duplicates = computed(() => duplicateProjectNames(projects.value))
const metrics = computed(() => {
  const sum = (key: Exclude<keyof DailyRuns, 'date'>) => totals.value.reduce((count, item) => count + item[key], 0)
  const done = sum('succeeded') + sum('failed')
  return [
    { key: 'attention', label: t('ux05.attention'), icon: 'clock', tone: 'warning', value: attentionTotal.value, note: t('dashboard.items') },
    { key: 'active', label: t('ux05.active'), icon: 'pipeline', tone: 'accent', value: activeTotal.value, note: t('dashboard.unfinished') },
    { key: 'activity', label: t('dashboard.success') + ' · ' + t('dashboard.period', { days: days.value }), icon: 'check', tone: 'success',
      value: done ? new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(sum('succeeded') / done) : '—',
      note: done ? sum('succeeded') + ' / ' + done + ' · ' + t('ux.rate') : t('dashboard.noDone') },
  ] as const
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
function attentionAction(item: AttentionItem) {
  if (item.reason === 'approval') return item.can_act ? t('ux05.canApprove') : t('ux05.cannotApprove')
  return item.can_act ? t('ux05.canAct') : t('ux05.viewOnly')
}
function projectLabel(project?: Project, fallback?: string) {
  if (!project) return fallback || '—'
  return duplicates.value.has(project.name) || workspace.multiple ? `${project.name} · ${project.organization_name}` : project.name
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
    :aria-busy="Object.values(state).includes('loading') && !workspace.failed"
  >
    <PageHeader
      :title="t('dashboard.title')"
      :summary="t('dashboard.summary')"
    >
      <button
        type="button"
        class="btn"
        :aria-label="t('status.refresh')"
        :disabled="!workspace.ready || workspace.failed"
        @click="refresh"
      >
        <AppIcon name="refresh" />
      </button>
      <label class="period-control">
        <AppIcon name="calendar" />
        <AppSelect
          :model-value="String(days)"
          :label="t('dashboard.range')"
          :options="[{ value: '7', label: t('dashboard.period', { days: 7 }) }, { value: '30', label: t('dashboard.period', { days: 30 }) }]"
          @update:model-value="days = Number($event)"
        />
      </label>
      <RouterLink
        v-if="workspace.manageable.length"
        class="btn"
        data-variant="primary"
        to="/projects/new"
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
    <template v-else>
      <div class="dashboard-kpis dashboard-kpis-compact">
        <article
          v-for="metric in metrics"
          :key="metric.key"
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
            <DashboardState
              :state="state[metric.key]"
              @retry="load(metric.key)"
            >
              <strong>{{ metric.value }}</strong>
              <small class="caption">{{ metric.note }}</small>
            </DashboardState>
          </div>
        </article>
      </div>
      <div class="dashboard-grid">
        <div class="dashboard-column">
          <section class="dashboard-panel dashboard-recent">
            <header>
              <h2>{{ t('dashboard.recent') }}</h2>
              <span class="caption">{{ t('dashboard.allTime') }}</span>
              <RouterLink to="/pipelines">{{ t('dashboard.viewAll') }}</RouterLink>
            </header>
            <DashboardState
              :state="state.recent"
              @retry="load('recent')"
            >
              <p
                v-if="!recent.length"
                class="dashboard-empty"
              >
                {{ !state.projects && !projects.some(project => project.permissions?.includes('pipeline.read')) ? t('dashboard.denied') : t('engine.empty') }}
              </p>
              <ul
                v-else
                class="dashboard-runs"
              >
                <li
                  v-for="run in recent"
                  :key="run.id"
                >
                  <RouterLink :to="{ name: 'pipeline', params: { id: run.id }, query: { project: run.project_id } }">
                    <span>
                      <strong>#{{ run.number }} {{ run.name }}</strong>
                      <small>{{ projectLabel(projectByID.get(run.project_id), run.project_name) }}</small>
                    </span>
                    <span
                      v-if="run.ref || run.sha"
                      class="caption"
                    >{{ run.ref }} {{ run.sha?.slice(0, 8) }}</span>
                    <StatusBadge :status="run.status" />
                    <span class="dashboard-times">
                      <time :datetime="run.created_at">{{ formatStamp(run.created_at, locale) }}</time>
                      <small v-if="run.finished_at">{{ t('engine.finished') }} {{ formatStamp(run.finished_at, locale) }} · {{ formatDuration(elapsedSeconds(run.created_at, run.finished_at), locale) }}</small>
                    </span>
                  </RouterLink>
                </li>
              </ul>
            </DashboardState>
          </section>
          <section
            class="dashboard-panel dashboard-chart dashboard-chart-compact"
          >
            <header>
              <h2>{{ t('dashboard.activity') }}</h2>
              <span
                v-if="!state.activity"
                class="caption"
              >{{ t('dashboard.createdUTC') }} · {{ dayLabel(activity[0]!.date) }} – {{ dayLabel(periodEnd) }}</span>
            </header>
            <DashboardState
              :state="state.activity"
              @retry="load('activity')"
            >
              <p
                v-if="!hasActivity"
                class="chart-legend"
              >
                {{ t('dashboard.noActivity') }}
              </p>
              <div
                v-else
                class="chart-legend"
              >
                <span
                  v-for="series in ['succeeded', 'failed', 'other']"
                  :key="series"
                  :data-state="series"
                >{{ t(series === 'other' ? 'dashboard.other' : `engine.state.${series}`) }}</span>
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
                      v-for="series in (['succeeded', 'failed', 'other'] as const)"
                      :key="series"
                      :data-state="series"
                      :style="{ height: `${item[series] / activityMax * 100}%` }"
                    />
                  </div>
                  <span>{{ days === 7 ? dayLabel(item.date, true) : item.date.getUTCDate() }}</span>
                </li>
              </ul>
            </DashboardState>
          </section>
        </div>
        <div class="dashboard-column">
          <section class="dashboard-panel dashboard-attention">
            <header>
              <h2>{{ t('ux05.attention') }} <span v-if="!state.attention">({{ attentionTotal }})</span></h2>
              <RouterLink to="/pipelines?attention=1">{{ t('dashboard.viewAll') }}</RouterLink>
            </header>
            <DashboardState
              :state="state.attention"
              @retry="load('attention')"
            >
              <p
                v-if="!attention.length"
                class="dashboard-empty"
              >
                {{ t('ux05.attentionEmpty') }}
              </p>
              <ul v-else>
                <li
                  v-for="item in attention"
                  :key="item.id"
                >
                  <RouterLink :to="{ name: 'pipeline', params: { id: item.run_id }, query: { project: item.project_id, job: item.job_name ? item.job_id : undefined } }">
                    <span>
                      <strong>#{{ item.run_number }} {{ item.run_name }}<template v-if="item.job_name"> · {{ item.job_name }}</template></strong>
                      <small>{{ projectLabel(projectByID.get(item.project_id), item.project_name) }}</small>
                    </span>
                    <span class="attention-action">
                      <StatusBadge :status="item.status" />
                      <small>{{ attentionAction(item) }}</small>
                    </span>
                  </RouterLink>
                </li>
              </ul>
            </DashboardState>
          </section>
          <section class="dashboard-panel">
            <header>
              <h2>{{ t('nav.projects') }} ({{ state.projects ? '—' : projects.length }})</h2>
              <RouterLink to="/projects">{{ t('dashboard.viewAll') }}</RouterLink>
            </header>
            <DashboardState
              :state="state.projects"
              @retry="load('projects')"
            >
              <p
                v-if="!projects.length"
                class="dashboard-empty"
              >
                {{ t('dashboard.noWorkspace') }}
              </p>
              <ul
                v-else
                class="dashboard-projects"
              >
                <li
                  v-for="project in projects.slice(0, 6)"
                  :key="project.id"
                >
                  <RouterLink :to="{ name: 'project', params: { id: project.id } }">
                    <span class="metric-icon"><AppIcon name="folder" /></span>
                    <span><strong>{{ project.name }}</strong><small v-if="duplicates.has(project.name) || workspace.multiple">{{ project.organization_name }}</small></span>
                    <span
                      v-if="latest.get(project.id)"
                      class="attention-action"
                    >
                      <StatusBadge :status="latest.get(project.id)!.status" />
                      <small>{{ dayLabel(new Date(latest.get(project.id)!.created_at)) }}</small>
                    </span>
                    <AppIcon
                      v-else
                      name="chevron"
                      :size="14"
                    />
                  </RouterLink>
                </li>
              </ul>
            </DashboardState>
          </section>
        </div>
      </div>
    </template>
  </section>
</template>
