<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { JobRun } from '../api/engine'
import { formatDuration, runningDuration } from '../composables/runTime'
import ActionMenu from './ActionMenu.vue'
import AppIcon from './AppIcon.vue'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ jobs: JobRun[]; selected: string; writable: boolean; pending: boolean; now: number }>()
const emit = defineEmits<{ select: [id: string]; play: [id: string]; retry: [id: string] }>()
const { t, locale } = useI18n()
const router = useRouter()
const search = ref('')
const status = ref('')
const statuses = computed(() => {
  const values = new Map<string, number>()
  for (const job of props.jobs) values.set(job.status, (values.get(job.status) ?? 0) + 1)
  return [...values]
})
const visible = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return props.jobs.filter(job => {
    if (status.value && job.status !== status.value) return false
    if (!query) return true
    const parts = [job.name, job.logical_name, job.instance_key, job.group, job.display_name, job.environment]
    if (job.matrix) parts.push(...Object.values(job.matrix))
    return parts.some(part => part?.toLocaleLowerCase().includes(query))
  })
})

function duration(job: JobRun) {
  const attempt = job.attempts.at(-1)
  return formatDuration(runningDuration(attempt?.created_at, attempt?.finished_at, job.status === 'running', props.now), locale.value)
}
function actions(job: JobRun) {
  return [
    { id: 'open', label: t('redesign.openJob'), icon: 'external' },
    ...(props.writable && job.status === 'manual' ? [{ id: 'play', label: t('engine.play'), icon: 'play', disabled: props.pending }] : []),
    ...(props.writable && ['failed', 'unknown', 'canceled'].includes(job.status) ? [{ id: 'retry', label: t('engine.retry'), icon: 'refresh', disabled: props.pending }] : []),
  ]
}
function act(action: string, id: string) {
  if (action === 'open') void router.push({ name: 'job', params: { id } })
  else if (action === 'play') emit('play', id)
  else if (action === 'retry') emit('retry', id)
}
</script>

<template>
  <section class="pipeline-panel jobs-panel">
    <header>
      <h2>{{ t('engine.jobs') }} <span class="tab-count">{{ jobs.length }}</span></h2>
    </header>
    <div class="job-filters">
      <label class="log-filter">
        <AppIcon
          name="search"
          :size="14"
        />
        <input
          v-model="search"
          type="search"
          class="app-control"
          :placeholder="t('polish.searchJobs')"
          :aria-label="t('polish.searchJobs')"
        >
      </label>
      <select
        v-model="status"
        class="app-control"
        :aria-label="t('polish.jobStatus')"
      >
        <option value="">
          {{ t('redesign.allStatuses') }}
        </option>
        <option
          v-for="[value, count] in statuses"
          :key="value"
          :value="value"
        >
          {{ t(`engine.state.${value}`) }} ({{ count }})
        </option>
      </select>
    </div>
    <div class="pipeline-job-list">
      <div
        v-for="job in visible"
        :key="job.id"
        class="pipeline-job-entry"
        :data-selected="job.id === selected"
      >
        <button
          type="button"
          class="pipeline-job-row"
          :aria-pressed="job.id === selected"
          :title="t(`engine.state.${job.status}`)"
          @click="$emit('select', job.id)"
        >
          <StatusIcon :status="job.status" />
          <span
            class="job-row-name"
            :title="job.name"
          >
            <span>{{ job.display_name || job.name }}</span>
            <small
              v-if="job.instance_key"
              class="job-row-instance"
            >{{ job.instance_key }}</small>
          </span>
          <small
            v-if="job.status === 'manual'"
            class="job-row-manual"
          >{{ t('engine.state.manual') }}</small>
          <small v-else>{{ duration(job) }}</small>
        </button>
        <ActionMenu
          size="sm"
          :label="t('polish.jobActions', { job: job.name })"
          :items="actions(job)"
          @select="act($event, job.id)"
        />
      </div>
      <p
        v-if="!visible.length"
        class="dashboard-empty"
      >
        {{ t('redesign.noFiltered') }}
      </p>
    </div>
  </section>
</template>
