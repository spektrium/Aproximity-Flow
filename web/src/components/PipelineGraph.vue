<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { JobRun } from '../api/engine'
import { runningDuration, formatDuration } from '../composables/runTime'
import { aggregate, dagColumns, dagJobSpan, jobSpan, rowSpan, stageRows, type ClusterRow } from '../features/jobGroups'
import AppIcon from './AppIcon.vue'
import AppButton from './AppButton.vue'
import IconButton from './IconButton.vue'
import { useFullscreen } from '../composables/fullscreen'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ stages: string[]; jobs: JobRun[]; selected: string; writable: boolean; playOnly?: boolean; retryOnly?: boolean; pending: boolean; now: number; storageKey?: string }>()
const emit = defineEmits<{ select: [id: string]; play: [id: string]; retry: [id: string]; playGroup: [payload: { name: string; ids: string[] }] }>()
const { t, te, locale } = useI18n()
const marker = useId()
const graph = ref<HTMLElement>()
const { expanded, fallback, toggle } = useFullscreen(graph)
const mode = ref<'dag' | 'stages'>('dag')
const viewport = ref<HTMLElement>()
const available = ref(0)
const scale = ref(1)
const query = ref('')
const statusFilter = ref('')
const gap = computed(() => mode.value === 'dag' ? 18 : 24)
const header = computed(() => mode.value === 'dag' ? 8 : 37)
const open = ref(new Set<string>())
const userAdjusted = ref(false)
const dragging = ref(false)
const columns = computed(() => {
  // Search and status filters dim unmatched jobs. They do not remove nodes or rewrite topology.
  if (mode.value === 'dag') return dagColumns(props.jobs, '', '', true)
  return props.stages.map(name => ({
    name,
    rows: stageRows(props.jobs.filter(job => job.stage === name), query.value, statusFilter.value),
  })).filter(stage => stage.rows.length)
})
const longestName = computed(() => Math.max(0, ...props.jobs.map(job => (job.display_name || job.name).length)))
const width = computed(() => {
  const named = Math.min(280, Math.max(188, Math.round(64 + longestName.value * 7.4)))
  const floor = mode.value === 'dag' ? named : 180
  if (!available.value) return floor
  const fitted = Math.floor((available.value - 24 - (columns.value.length - 1) * gap.value) / Math.max(1, columns.value.length))
  if (mode.value === 'dag' && columns.value.length <= 8 && fitted >= 168) return Math.min(280, Math.max(168, Math.min(Math.max(floor, 200), fitted)))
  return Math.max(mode.value === 'dag' ? 168 : floor, Math.min(280, fitted || floor))
})
const layout = computed(() => {
  const nodes = new Map<string, { x: number; y: number; stage: number; ids: string[] }>()
  let height = header.value + 44
  columns.value.forEach((stage, column) => {
    let cursor = header.value
    for (const row of stage.rows) {
      const span = mode.value === 'dag' ? dagJobSpan : jobSpan
      const point = { x: column * (width.value + gap.value), y: cursor + 19, stage: column, ids: row.jobs.map(job => job.id) }
      if (row.kind === 'group' && open.value.has(row.key) && mode.value === 'dag') {
        for (const job of row.jobs) nodes.set(job.name, point)
        row.jobs.forEach((job, index) => {
          nodes.set(job.name, {
            x: point.x,
            y: cursor + span + index * 32 + 16,
            stage: column,
            ids: [job.id],
          })
        })
      } else {
        for (const job of row.jobs) nodes.set(job.name, point)
      }
      cursor += rowSpan(row.kind, row.jobs.length, open.value.has(row.key), span)
    }
    height = Math.max(height, cursor)
  })
  return { nodes, height: height + 12 }
})
const positions = computed(() => layout.value.nodes)
const boardWidth = computed(() => Math.max(width.value, columns.value.length * (width.value + gap.value) - gap.value))
const boardHeight = computed(() => layout.value.height)
const statuses = computed(() => {
  const values = new Map<string, number>()
  for (const job of props.jobs) values.set(job.status, (values.get(job.status) ?? 0) + 1)
  return [...values]
})
const focusItems = computed(() => columns.value.flatMap((stage, index) => stage.rows.flatMap(row => {
  if (row.kind === 'group' && !open.value.has(row.key)) return [{ id: row.jobs[0].id, stage: index, group: row.key }]
  return row.jobs.map(job => ({ id: job.id, stage: index, group: row.kind === 'group' ? row.key : undefined }))
})))
const edges = computed(() => {
  const seen = new Set<string>()
  return props.jobs.flatMap(job => {
    const target = positions.value.get(job.name)
    if (!target) return []
    return job.needs.flatMap(need => {
      const source = positions.value.get(need)
      if (!source || source === target) return []
      const key = `${source.ids[0]}:${target.ids[0]}`
      if (seen.has(key)) return []
      seen.add(key)
      const related = relatedNames.value
      const edge = {
        key,
        selected: source.ids.includes(props.selected) || target.ids.includes(props.selected),
        inbound: target.ids.includes(props.selected),
        outbound: source.ids.includes(props.selected),
        related: related.has(need) || related.has(job.name),
      }
      const x = source.x + width.value - 7
      const right = x + 13
      const end = target.x + 5
      if (source.stage === target.stage) return [{ ...edge, path: `M${x},${source.y} H${right} V${target.y} H${x + 1}` }]
      const left = end - 14
      if (target.stage > source.stage + 1 || target.stage < source.stage) {
        return [{ ...edge, path: `M${x},${source.y} H${right} V7 H${left} V${target.y} H${end - 1}` }]
      }
      const mid = (x + end) / 2
      return [{ ...edge, path: `M${x},${source.y} C${mid},${source.y} ${mid},${target.y} ${end - 1},${target.y}` }]
    })
  })
})
let observer: ResizeObserver | undefined
onMounted(() => {
  open.value = readOpen(storageId())
  if (!viewport.value) return
  const element = viewport.value
  available.value = element.clientWidth
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(() => { available.value = element.clientWidth })
  observer.observe(element)
})
onUnmounted(() => observer?.disconnect())
watch(() => props.storageKey, () => { open.value = readOpen(storageId()) })
const relatedNames = computed(() => {
  const selected = props.jobs.find(job => job.id === props.selected)
  const names = new Set<string>()
  if (!selected) return names
  names.add(selected.name)
  for (const need of selected.needs) names.add(need)
  for (const job of props.jobs) if (job.needs.includes(selected.name)) names.add(job.name)
  return names
})
watch([() => props.jobs.map(job => job.id).join(), mode, available], async () => {
  if (mode.value !== 'dag' || !available.value || userAdjusted.value) return
  await nextTick()
  initialScale()
})

function storageId() {
  return `aflow.graph.open.${props.storageKey || 'default'}`
}
function readOpen(key: string) {
  try {
    const parsed = JSON.parse(sessionStorage.getItem(key) || '[]') as unknown
    return new Set(Array.isArray(parsed) ? parsed.filter((item): item is string => typeof item === 'string') : [])
  } catch {
    return new Set<string>()
  }
}
function persist(value: Set<string>) {
  try {
    sessionStorage.setItem(storageId(), JSON.stringify([...value]))
  } catch {
    /* The graph still works when the browser refuses storage. */
  }
}
function setOpen(key: string) {
  const next = new Set(open.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  open.value = next
  persist(next)
}
function fittedScale() {
  const widthFit = (available.value - 28) / Math.max(1, boardWidth.value)
  const height = viewport.value?.clientHeight || 0
  const heightFit = height > 40 ? (height - 16) / Math.max(1, boardHeight.value) : 1
  return Math.min(1.4, Math.max(.32, Math.min(widthFit, heightFit, 1)))
}
function initialScale() {
  const fitted = fittedScale()
  scale.value = fitted >= .94 ? 1 : Math.max(.72, fitted)
  viewport.value?.scrollTo({ left: 0, top: 0 })
}
function fit() {
  userAdjusted.value = true
  scale.value = fittedScale()
  viewport.value?.scrollTo({ left: 0, top: 0 })
}
function actualSize() {
  userAdjusted.value = true
  scale.value = 1
}
function zoomBy(delta: number) {
  userAdjusted.value = true
  scale.value = Math.min(1.4, Math.max(.32, scale.value + delta))
}
function centerSelected() {
  const job = props.jobs.find(item => item.id === props.selected)
  const point = job ? positions.value.get(job.name) : undefined
  const view = viewport.value
  if (!point || !view) return
  userAdjusted.value = true
  view.scrollTo({
    left: Math.max(0, point.x * scale.value - view.clientWidth / 2 + width.value / 2),
    top: Math.max(0, point.y * scale.value - view.clientHeight / 2),
  })
}
function onPointerDown(event: PointerEvent) {
  const target = event.target as HTMLElement | null
  if (event.button !== 0 || target?.closest('button, a, input, select')) return
  const view = viewport.value
  if (!view) return
  dragging.value = true
  userAdjusted.value = true
  view.setPointerCapture(event.pointerId)
  view.dataset.panX = String(event.clientX)
  view.dataset.panY = String(event.clientY)
}
function onPointerMove(event: PointerEvent) {
  const view = viewport.value
  if (!dragging.value || !view) return
  const lastX = Number(view.dataset.panX || event.clientX)
  const lastY = Number(view.dataset.panY || event.clientY)
  view.scrollLeft -= event.clientX - lastX
  view.scrollTop -= event.clientY - lastY
  view.dataset.panX = String(event.clientX)
  view.dataset.panY = String(event.clientY)
}
function onPointerUp(event: PointerEvent) {
  dragging.value = false
  viewport.value?.releasePointerCapture(event.pointerId)
}
function onWheel(event: WheelEvent) {
  if (!event.ctrlKey && !event.metaKey) return
  event.preventDefault()
  zoomBy(event.deltaY > 0 ? -.08 : .08)
}
function approvalGate(job: JobRun) {
  return job.status === 'awaiting_approval' || job.queue_reason === 'approval'
}
function minimapStyle(name: string) {
  const point = positions.value.get(name)
  if (!point) return undefined
  return {
    left: `${(point.x / Math.max(1, boardWidth.value)) * 100}%`,
    top: `${(point.y / Math.max(1, boardHeight.value)) * 100}%`,
  }
}
function finished(jobs: JobRun[]) {
  return jobs.filter(job => ['succeeded', 'failed', 'approval_expired', 'approval_rejected', 'skipped', 'canceled', 'unknown'].includes(job.status)).length
}
function succeeded(jobs: JobRun[]) {
  return jobs.filter(job => job.status === 'succeeded').length
}
function stageJobs(rows: ClusterRow<JobRun>[]) {
  return rows.flatMap(row => row.jobs)
}
function stageProgress(jobs: JobRun[]) {
  return t('redesign.stageProgress', { done: finished(jobs), total: jobs.length, succeeded: succeeded(jobs) })
}
function duration(job: JobRun) {
  const attempt = job.attempts.at(-1)
  return formatDuration(runningDuration(attempt?.created_at, attempt?.finished_at, job.status === 'running', props.now), locale.value)
}
function stateLabel(job: JobRun) {
  if (job.status === 'manual' && job.optional) return t('compiler.optionalManual')
  const state = t(`engine.state.${job.status}`)
  if (!job.queue_reason || !['queued', 'pending', 'waiting_lock'].includes(job.status)) return state
  const key = `runners.waiting.${job.queue_reason}`
  return te(key) ? `${state} · ${t(key)}` : state
}
function tone(jobs: JobRun[]) {
  return aggregate(jobs).tone
}
function summary(jobs: JobRun[]) {
  const { counts } = aggregate(jobs)
  const locks = jobs.filter(job => job.status === 'waiting_lock').length
  const approvals = jobs.filter(job => job.status === 'awaiting_approval').length
  const parts: Array<[string, number]> = [
    ['running', counts.running],
    ['failed', counts.failed],
    ['unknown', counts.unknown],
    ['canceled', counts.canceled],
    ['manual', jobs.filter(job => job.status === 'manual' && !job.optional).length],
    ['optional', jobs.filter(job => job.status === 'manual' && job.optional).length],
    ['approval', approvals],
    ['lock', locks],
    ['pending', counts.pending + counts.blocked - approvals - locks],
    ['skipped', counts.skipped],
    ['passed', counts.passed],
  ]
  return parts.filter(([, count]) => count > 0).map(([key, count]) => t(`polish.groupCount.${key}`, { count })).join(' · ')
}
function jobVisible(job: JobRun) {
  if (statusFilter.value && job.status !== statusFilter.value) return false
  const needle = query.value.trim().toLocaleLowerCase()
  if (!needle) return true
  return [job.name, job.display_name, job.logical_name, job.instance_key].some(part => part?.toLocaleLowerCase().includes(needle))
}
function memberName(job: JobRun, jobs: JobRun[]) {
  if (!job.instance_key) return job.display_name || job.name
  return jobs.some(other => other.logical_name !== job.logical_name) ? job.name : job.instance_key
}
function groupStyle(row: ClusterRow<JobRun>) {
  if (!open.value.has(row.key)) return undefined
  // Reserve three pixels between cards after accounting for both borders
  // and the divider, keeping the final member fully visible.
  return { height: `${rowSpan('group', row.jobs.length, true, mode.value === 'dag' ? dagJobSpan : jobSpan) - 3}px`, marginBottom: '3px' }
}
function manualIds(row: ClusterRow<JobRun>) {
  return row.jobs.filter(job => job.status === 'manual' && !job.play_blocked && jobVisible(job)).map(job => job.id)
}
function canPlay(job: JobRun) {
  return Boolean((props.writable || props.playOnly) && job.status === 'manual')
}
function canRetry(job: JobRun) {
  return Boolean((props.writable || props.retryOnly) && ['failed', 'unknown', 'canceled', 'approval_rejected', 'approval_expired'].includes(job.status))
}
function onKey(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null
  if (target && ['INPUT', 'SELECT', 'TEXTAREA'].includes(target.tagName)) return
  const items = focusItems.value
  if (!items.length) return
  const index = Math.max(0, items.findIndex(item => item.id === props.selected))
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    const next = items[Math.min(items.length - 1, Math.max(0, index + (event.key === 'ArrowDown' ? 1 : -1)))]
    emit('select', next.id)
  } else if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    event.preventDefault()
    const stage = items[index]?.stage ?? 0
    const nextStage = event.key === 'ArrowRight' ? stage + 1 : stage - 1
    const next = items.find(item => item.stage === nextStage)
    if (next) emit('select', next.id)
  } else if (event.key === 'Enter' && target === viewport.value && items[index]?.group) {
    event.preventDefault()
    setOpen(items[index].group!)
  }
}
</script>

<template>
  <section
    ref="graph"
    class="pipeline-graph"
    :data-expanded="fallback"
    :aria-label="t('polish.pipelineGraph')"
  >
    <header class="graph-header">
      <h2><AppIcon name="graph" />{{ t('polish.pipelineGraph') }}</h2>
      <div class="graph-tools">
        <label class="log-filter graph-filter">
          <AppIcon
            name="search"
            :size="14"
          />
          <input
            v-model="query"
            type="search"
            class="app-control"
            :placeholder="t('polish.searchGraph')"
            :aria-label="t('polish.searchGraph')"
          >
        </label>
        <select
          v-model="statusFilter"
          class="app-control graph-status"
          :aria-label="t('polish.graphStatus')"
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
        <div
          class="button-segment"
          role="group"
          :aria-label="t('polish.graphView')"
        >
          <AppButton
            variant="ghost"
            size="sm"
            :pressed="mode === 'dag'"
            :title="t('polish.graphView') + ' · DAG'"
            @click="mode = 'dag'"
          >
            DAG
          </AppButton>
          <AppButton
            variant="ghost"
            size="sm"
            :pressed="mode === 'stages'"
            :title="t('polish.stages')"
            @click="mode = 'stages'"
          >
            {{ t('polish.stages') }}
          </AppButton>
        </div>
        <div class="tool-group">
          <IconButton
            size="sm"
            icon="minus"
            :label="t('redesign.zoomOut')"
            :disabled="mode === 'stages' || scale <= .32"
            @click="zoomBy(-.15)"
          />
          <span
            class="graph-zoom"
            :aria-label="t('ux05.graphZoom', { value: Math.round(scale * 100) })"
          >{{ Math.round(scale * 100) }}%</span>
          <IconButton
            size="sm"
            icon="plus"
            :label="t('redesign.zoomIn')"
            :disabled="mode === 'stages' || scale >= 1.4"
            @click="zoomBy(.15)"
          />
          <IconButton
            size="sm"
            icon="fit"
            :label="t('redesign.graphFit')"
            :disabled="mode === 'stages'"
            @click="fit()"
          />
          <IconButton
            size="sm"
            icon="refresh"
            :label="t('ux05.graphActual')"
            :disabled="mode === 'stages' || scale === 1"
            @click="actualSize()"
          />
          <IconButton
            size="sm"
            icon="search"
            :label="t('ux05.graphCenter')"
            :disabled="mode === 'stages' || !selected"
            @click="centerSelected()"
          />
        </div>
        <IconButton
          size="sm"
          :icon="expanded ? 'minimize' : 'fit'"
          :label="t(expanded ? 'polish.exitFullscreen' : 'polish.fullscreenGraph')"
          :pressed="expanded"
          @click="toggle"
        />
      </div>
    </header>
    <div
      ref="viewport"
      class="graph-viewport"
      :data-view="mode"
      tabindex="0"
      :aria-label="t('engine.graph')"
      :data-dragging="dragging"
      @keydown="onKey"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
      @wheel="onWheel"
    >
      <p
        v-if="jobs.length && !columns.length"
        class="graph-empty caption"
      >
        {{ t('redesign.noFiltered') }}
      </p>
      <div
        v-else
        class="graph-board"
        :style="mode === 'dag' ? { width: boardWidth + 'px', minHeight: boardHeight + 'px', zoom: scale } : undefined"
      >
        <svg
          v-if="mode === 'dag'"
          class="graph-edges"
          :viewBox="`0 0 ${boardWidth} ${boardHeight}`"
          :width="boardWidth"
          :height="boardHeight"
          aria-hidden="true"
        >
          <defs>
            <marker
              :id="marker"
              viewBox="0 0 8 8"
              refX="7"
              refY="4"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path
                d="M1 1 7 4 1 7"
                fill="none"
                stroke="context-stroke"
              />
            </marker>
          </defs>
          <path
            v-for="edge in edges"
            :key="edge.key"
            :d="edge.path"
            :data-selected="edge.selected"
            :data-inbound="edge.inbound"
            :data-outbound="edge.outbound"
            fill="none"
            stroke="currentColor"
            stroke-width="1.25"
            :marker-end="`url(#${marker})`"
          />
        </svg>
        <div
          class="graph-columns"
          :style="{ gap: gap + 'px' }"
        >
          <section
            v-for="(stage, index) in columns"
            :key="(stage.name || 'dag') + '-' + index"
            class="graph-stage"
            :style="mode === 'dag' ? { width: width + 'px' } : undefined"
            :data-complete="stageJobs(stage.rows).every(job => job.status === 'succeeded')"
          >
            <h2 v-if="mode === 'stages' || stage.name">
              <strong
                class="graph-stage-name"
                :title="stage.name"
              >{{ stage.name }}</strong>
              <span
                :title="stageProgress(stageJobs(stage.rows))"
                :aria-label="stageProgress(stageJobs(stage.rows))"
              >
                {{ finished(stageJobs(stage.rows)) }}/{{ stageJobs(stage.rows).length }}
              </span>
            </h2>
            <template
              v-for="row in stage.rows"
              :key="row.key"
            >
              <article
                v-if="row.kind === 'job'"
                class="graph-job"
                :data-selected="row.jobs[0].id === selected"
                :data-status="row.jobs[0].status"
                :data-related="relatedNames.has(row.jobs[0].name)"
                :data-approval="approvalGate(row.jobs[0])"
                :data-dimmed="Boolean((query || statusFilter) && !jobVisible(row.jobs[0]))"
              >
                <button
                  type="button"
                  class="graph-select"
                  :aria-pressed="row.jobs[0].id === selected"
                  @click="emit('select', row.jobs[0].id)"
                >
                  <StatusIcon :status="row.jobs[0].status" />
                  <span><strong :title="row.jobs[0].name">{{ row.jobs[0].display_name || row.jobs[0].name }}</strong><small :title="stateLabel(row.jobs[0])">{{ stateLabel(row.jobs[0]) }}</small><small
                    v-if="approvalGate(row.jobs[0])"
                    class="graph-gate"
                  >{{ t('ux05.approvalGate') }}</small></span>
                  <span class="graph-duration">{{ duration(row.jobs[0]) }}</span>
                </button>
                <div
                  v-if="canPlay(row.jobs[0]) || canRetry(row.jobs[0])"
                  class="graph-actions"
                >
                  <IconButton
                    v-if="canPlay(row.jobs[0])"
                    class="graph-play"
                    size="xs"
                    icon="play"
                    :disabled="pending || Boolean(row.jobs[0].play_blocked)"
                    :label="row.jobs[0].play_blocked ? t(`polish.playBlocked.${row.jobs[0].play_blocked}`) : t('engine.play')"
                    @click="emit('play', row.jobs[0].id)"
                  />
                  <IconButton
                    v-if="canRetry(row.jobs[0])"
                    class="graph-play"
                    size="xs"
                    icon="refresh"
                    :disabled="pending"
                    :label="t('engine.retry')"
                    @click="emit('retry', row.jobs[0].id)"
                  />
                </div>
              </article>
              <article
                v-else
                class="graph-job graph-group"
                :style="groupStyle(row)"
                :data-selected="row.jobs.some(job => job.id === selected)"
                :data-status="tone(row.jobs)"
                :data-open="open.has(row.key)"
              >
                <div class="graph-group-head">
                  <button
                    type="button"
                    class="graph-select"
                    :aria-pressed="row.jobs.some(job => job.id === selected)"
                    @click="emit('select', (row.jobs.find(job => job.id === selected) ?? row.jobs[0]).id)"
                  >
                    <StatusIcon :status="tone(row.jobs)" />
                    <span>
                      <strong :title="row.name">{{ row.name }}</strong>
                      <small :title="summary(row.jobs)">{{ t('polish.groupJobs', { count: row.jobs.length }) }} · {{ summary(row.jobs) }}</small>
                    </span>
                  </button>
                  <button
                    type="button"
                    class="graph-disclose"
                    :aria-expanded="open.has(row.key)"
                    :aria-label="t(open.has(row.key) ? 'polish.collapseGroup' : 'polish.expandGroup', { group: row.name })"
                    @click="setOpen(row.key)"
                  >
                    <AppIcon
                      :name="open.has(row.key) ? 'down' : 'chevron'"
                      :size="14"
                    />
                  </button>
                  <div
                    v-if="(writable || playOnly) && manualIds(row).length"
                    class="graph-actions"
                  >
                    <IconButton
                      class="graph-play"
                      size="xs"
                      icon="play"
                      :disabled="pending"
                      :label="t('polish.playAll', { group: row.name })"
                      @click="emit('playGroup', { name: row.name, ids: manualIds(row) })"
                    />
                  </div>
                </div>
                <div
                  v-if="open.has(row.key)"
                  class="graph-group-members"
                >
                  <div
                    v-for="job in row.jobs"
                    :key="job.id"
                    class="graph-member"
                    :data-selected="job.id === selected"
                    :data-status="job.status"
                    :data-dimmed="Boolean((query || statusFilter) && !jobVisible(job))"
                  >
                    <button
                      type="button"
                      class="graph-select"
                      :aria-pressed="job.id === selected"
                      @click="emit('select', job.id)"
                    >
                      <StatusIcon :status="job.status" />
                      <span><strong :title="job.name">{{ memberName(job, row.jobs) }}</strong><small>{{ stateLabel(job) }}</small></span>
                    </button>
                    <div
                      v-if="canPlay(job) || canRetry(job)"
                      class="graph-actions"
                    >
                      <IconButton
                        v-if="canPlay(job)"
                        class="graph-play"
                        size="xs"
                        icon="play"
                        :disabled="pending || Boolean(job.play_blocked)"
                        :label="job.play_blocked ? t(`polish.playBlocked.${job.play_blocked}`) : t('engine.play')"
                        @click="emit('play', job.id)"
                      />
                      <IconButton
                        v-if="canRetry(job)"
                        class="graph-play"
                        size="xs"
                        icon="refresh"
                        :disabled="pending"
                        :label="t('engine.retry')"
                        @click="emit('retry', job.id)"
                      />
                    </div>
                  </div>
                </div>
              </article>
            </template>
          </section>
        </div>
      </div>
      <div
        v-if="mode === 'dag' && jobs.length > 8"
        class="graph-minimap"
        aria-hidden="true"
      >
        <span
          v-for="job in jobs"
          :key="job.id"
          class="graph-minimap-node"
          :data-status="job.status"
          :data-selected="job.id === selected"
          :style="minimapStyle(job.name)"
        />
      </div>
    </div>
  </section>
</template>
