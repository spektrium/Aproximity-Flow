<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { JobRun } from '../api/engine'
import { runningDuration, formatDuration } from '../composables/runTime'
import { aggregate, dagColumns, dagJobSpan, jobSpan, memberHeight, visibleMembers, rowSpan, stageRows, type ClusterRow } from '../features/jobGroups'
import AppIcon from './AppIcon.vue'
import AppButton from './AppButton.vue'
import AppSelect from './AppSelect.vue'
import IconButton from './IconButton.vue'
import { useFullscreen } from '../composables/fullscreen'
import { workspacePrefs } from '../features/runWorkspace'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ stages: string[]; jobs: JobRun[]; selected: string; writable: boolean; playOnly?: boolean; retryOnly?: boolean; pending: boolean; now: number; storageKey?: string }>()
const emit = defineEmits<{ height: [pixels: number]; select: [id: string]; play: [id: string]; retry: [id: string]; playGroup: [payload: { name: string; ids: string[] }] }>()
const { t, te, locale } = useI18n()
const marker = useId()
const graph = ref<HTMLElement>()
const { expanded, fallback, toggle } = useFullscreen(graph)
const prefs = inject(workspacePrefs, null)
const mode = ref<'dag' | 'stages'>(prefs?.value.stages ? 'stages' : 'dag')
watch(mode, value => { if (prefs) prefs.value.stages = value === 'stages' })
watch(() => prefs?.value.stages, stages => { mode.value = stages ? 'stages' : 'dag' })
const viewport = ref<HTMLElement>()
const available = ref(0)
const availableHeight = ref(0)
const inset = ref(40)
const scale = ref(1)
const fitting = ref(false)
const fitColumns = ref(0)
const query = ref('')
const statusFilter = ref('')
const gap = computed(() => mode.value === 'dag' ? (fitting.value ? 10 : 18) : 24)
const dagCard = computed(() => fitting.value ? 44 : 72)
const nodeSpan = computed(() => mode.value === 'dag' ? (fitting.value ? 44 : dagJobSpan) : jobSpan)
const rowGap = computed(() => fitting.value ? 10 : folded.value ? 34 : gap.value)
const header = computed(() => mode.value === 'dag' ? 8 : 37)
const open = ref(new Set<string>())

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
const contentWidth = computed(() => Math.max(0, available.value - inset.value))
const width = computed(() => {
  const named = Math.min(220, Math.max(196, Math.round(64 + longestName.value * 7.4)))
  const floor = mode.value === 'dag' ? named : 180
  if (!available.value) return floor
  const fitted = Math.floor((contentWidth.value - (columns.value.length - 1) * gap.value) / Math.max(1, columns.value.length))
  if (mode.value === 'dag' && fitting.value && columns.value.length > 8) return Math.min(132, Math.max(112, fitted || 112))
  // Shrink toward a readable floor so a short chain can stay at 100%. Do not stretch cards to fill a wide canvas.
  if (mode.value === 'dag' && columns.value.length <= 8) {
    // Prefer one readable row. If the named card width would drop a column, shrink toward 148 so the row uses the canvas.
    if (fitted >= 148) return Math.min(floor, Math.max(148, fitted))
    if (contentWidth.value >= 148) return 148
    return floor
  }
  if (mode.value === 'dag' && columns.value.length > 8) return Math.min(280, Math.max(176, floor))
  return Math.max(mode.value === 'dag' ? 132 : floor, Math.min(280, fitted || floor))
})
const colsPerRow = computed(() => {
  if (mode.value !== 'dag' || !available.value) return Math.max(1, columns.value.length)
  if (fitting.value && fitColumns.value) return Math.min(columns.value.length, Math.max(1, fitColumns.value))
  const perRow = Math.max(1, Math.floor((contentWidth.value + gap.value) / (width.value + gap.value)))
  if (columns.value.length <= 8) {
    const oneRow = columns.value.length * width.value + Math.max(0, columns.value.length - 1) * gap.value
    if (oneRow <= contentWidth.value) return Math.max(1, columns.value.length)
    return Math.min(columns.value.length, perRow)
  }
  return perRow
})
const folded = computed(() => mode.value === 'dag' && columns.value.length > colsPerRow.value)
const layout = computed(() => {
  const nodes = new Map<string, { x: number; y: number; stage: number; ids: string[] }>()
  const span = nodeSpan.value
  const dag = mode.value === 'dag'
  // DAG columns already have a single top inset. Repeating the stage header in
  // every folded row pushes connectors below the cards they should join.
  const inset = dag ? 9 : header.value
  const card = dag ? dagCard.value : 38
  const columnHeights = columns.value.map((stage) => {
    let cursor = dag ? 0 : header.value
    for (const row of stage.rows) cursor += rowSpan(row.kind, row.jobs.length, open.value.has(row.key), span)
    return Math.max(cursor, dag ? span : header.value + 44)
  })
  const perRow = colsPerRow.value
  const rowHeights: number[] = []
  for (let index = 0; index < columns.value.length; index += perRow) {
    rowHeights.push(Math.max(...columnHeights.slice(index, index + perRow), dag ? span : header.value + 44))
  }
  const rowOffset = (column: number) => {
    let offset = 0
    for (let row = 0; row < Math.floor(column / perRow); row++) offset += rowHeights[row] + rowGap.value
    return offset
  }
  columns.value.forEach((stage, column) => {
    let cursor = dag ? 0 : header.value
    const x = (column % perRow) * (width.value + gap.value)
    const yBase = rowOffset(column)
    for (const row of stage.rows) {
      const point = { x, y: yBase + inset + cursor + card / 2, stage: column, ids: row.jobs.map(job => job.id) }
      if (row.kind === 'group' && open.value.has(row.key) && dag) {
        for (const job of row.jobs) nodes.set(job.name, point)
        row.jobs.forEach((job, index) => {
          nodes.set(job.name, {
            x: point.x,
            y: yBase + inset + cursor + card + Math.min(index, visibleMembers - 1) * memberHeight + memberHeight / 2,
            stage: column,
            ids: [job.id],
          })
        })
      } else {
        for (const job of row.jobs) nodes.set(job.name, point)
      }
      cursor += rowSpan(row.kind, row.jobs.length, open.value.has(row.key), span)
    }
  })
  const rows = rowHeights.reduce((sum, value) => sum + value, 0) + Math.max(0, rowHeights.length - 1) * rowGap.value
  return { nodes, rowOffset, height: (dag ? inset : 0) + rows + 12 }
})
const positions = computed(() => layout.value.nodes)
const boardWidth = computed(() => Math.max(width.value, Math.min(columns.value.length, colsPerRow.value) * (width.value + gap.value) - gap.value))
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
      const x = source.x + width.value
      const right = x + 6
      const end = target.x
      if (source.stage === target.stage) return [{ ...edge, path: `M${x},${source.y} H${right} V${target.y} H${x + 1}` }]
      const sourceRow = Math.floor(source.stage / colsPerRow.value)
      const targetRow = Math.floor(target.stage / colsPerRow.value)
      if (sourceRow !== targetRow) {
        // Route along the gutter above the target row, even when several
        // folded rows separate two dependent jobs.
        const between = layout.value.rowOffset(target.stage) + 3
        return [{ ...edge, path: `M${x},${source.y} H${right} V${between} H${end - 6} V${target.y} H${end - 1}` }]
      }
      const left = end - 6
      if (target.stage > source.stage + 1 || target.stage < source.stage) {
        return [{ ...edge, path: `M${x},${source.y} H${right} V${layout.value.rowOffset(target.stage) + 3} H${left} V${target.y} H${end - 1}` }]
      }
      const mid = (x + end) / 2
      if (Math.abs(source.y - target.y) > 8) {
        return [{ ...edge, path: `M${x},${source.y} H${mid} V${target.y} H${end - 1}` }]
      }
      return [{ ...edge, path: `M${x},${source.y} C${mid},${source.y} ${mid},${target.y} ${end - 1},${target.y}` }]
    })
  })
})
let observer: ResizeObserver | undefined
function measureViewport() {
  const element = viewport.value
  if (!element?.clientWidth) return
  available.value = element.clientWidth
  availableHeight.value = element.clientHeight
  const styles = getComputedStyle(element)
  const left = Number.parseFloat(styles.paddingLeft)
  const right = Number.parseFloat(styles.paddingRight)
  if (Number.isFinite(left) && Number.isFinite(right) && left + right > 0) inset.value = left + right
}
onMounted(() => {
  restoreGraph()
  window.addEventListener('pagehide', saveGraph)
  if (!viewport.value) return
  measureViewport()
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(() => { measureViewport() })
  observer.observe(viewport.value)
})
onUnmounted(() => observer?.disconnect())
onBeforeUnmount(() => {
  window.removeEventListener('pagehide', saveGraph)
  saveGraph()
})
watch([boardHeight, mode], ([height, view]) => emit('height', view === 'dag' ? height + 77 : 320), { immediate: true })
const relatedNames = computed(() => {
  const selected = props.jobs.find(job => job.id === props.selected)
  const names = new Set<string>()
  if (!selected) return names
  names.add(selected.name)
  for (const need of selected.needs) names.add(need)
  for (const job of props.jobs) if (job.needs.includes(selected.name)) names.add(job.name)
  return names
})
const cacheKey = 'aflow.runGraphs.v1'
function cache() {
  try {
    const entries = JSON.parse(sessionStorage.getItem(cacheKey) ?? '[]')
    return Array.isArray(entries) ? entries.filter(entry => typeof entry?.id === 'string').slice(0, 12) : []
  } catch { return [] }
}
let pan = { left: 0, top: 0 }
function rememberPan() {
  const el = viewport.value
  if (el?.clientWidth) pan = { left: el.scrollLeft, top: el.scrollTop }
}
function saveGraph() {
  const id = props.storageKey
  if (!id) return
  rememberPan()
  const state = { id, ...pan, scale: scale.value, groups: [...open.value], fit: fitting.value, columns: fitColumns.value }
  try {
    sessionStorage.setItem(cacheKey, JSON.stringify([state, ...cache().filter(item => item.id !== id)].slice(0, 12)))
  } catch { /* Private browsing or quota. */ }
}
function restoreGraph() {
  const state = cache().find(entry => entry.id === props.storageKey)
  if (!state) return
  if (Array.isArray(state.groups)) open.value = new Set(state.groups.filter((id: unknown) => typeof id === 'string'))
  if (Number.isFinite(state.scale)) scale.value = Math.min(1.4, Math.max(.01, state.scale))
  if (state.fit === true && Number.isInteger(state.columns) && state.columns > 0) {
    fitting.value = true
    fitColumns.value = Math.min(state.columns, props.jobs.length)
  }
  pan = { left: Number.isFinite(state.left) ? state.left : 0, top: Number.isFinite(state.top) ? state.top : 0 }
  void nextTick(() => viewport.value?.scrollTo?.(pan))
}
function setOpen(key: string) {
  const next = new Set(open.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  open.value = next
  saveGraph()
}
function viewportBox() {
  const view = viewport.value
  const styles = view ? getComputedStyle(view) : undefined
  const padX = styles ? Number.parseFloat(styles.paddingLeft) + Number.parseFloat(styles.paddingRight) : inset.value
  const padY = styles ? Number.parseFloat(styles.paddingTop) + Number.parseFloat(styles.paddingBottom) : 16
  const width = Math.max(1, (view?.clientWidth || available.value) - (Number.isFinite(padX) ? padX : inset.value))
  const visible = view ? Math.min(view.clientHeight, Math.max(0, window.innerHeight - view.getBoundingClientRect().top - 16)) : 0
  const rawHeight = visible || view?.clientHeight || 0
  const height = rawHeight > 40 ? rawHeight - (Number.isFinite(padY) ? padY : 16) : 0
  return { width: Math.max(1, width - 8), height: height > 8 ? height - 8 : height }
}
function fittedScale() {
  const box = viewportBox()
  const widthFit = box.width / Math.max(1, boardWidth.value)
  const heightFit = box.height > 0 ? box.height / Math.max(1, boardHeight.value) : 1
  if (widthFit >= 1 && heightFit >= 1) return 1
  // User Fit shrinks the graph into the viewport. Initial scale stays separate and readable.
  return Math.min(1, Math.max(.01, Math.floor(Math.min(widthFit, heightFit) * 100) / 100))
}
function bestFitColumns() {
  const total = columns.value.length
  if (total <= 8) return total
  const box = viewportBox()
  const nodeW = Math.min(132, Math.max(112, width.value || 112))
  const nodeH = Math.max(nodeSpan.value + rowGap.value, 56)
  let best = Math.max(1, Math.floor((box.width + gap.value) / (nodeW + gap.value)))
  let bestScale = 0
  for (let cols = 1; cols <= total; cols++) {
    const rows = Math.ceil(total / cols)
    const boardW = cols * nodeW + (cols - 1) * gap.value
    const boardH = rows * nodeH
    const next = Math.min(1, box.width / Math.max(1, boardW), box.height > 0 ? box.height / Math.max(1, boardH) : 1)
    if (next > bestScale + 0.005) {
      bestScale = next
      best = cols
    }
  }
  return best
}
const boardFits = computed(() => {
  if (mode.value !== 'dag' || !available.value || !availableHeight.value) return false
  const box = viewportBox()
  return boardWidth.value * scale.value <= box.width + 1 && (box.height <= 0 || boardHeight.value * scale.value <= box.height + 1)
})
async function fit() {
  // Long chains reflow so Fit fills the viewport instead of leaving a narrow strip.
  fitting.value = columns.value.length > 8
  fitColumns.value = fitting.value ? bestFitColumns() : 0
  await nextTick()
  scale.value = fittedScale()
  // The overview hint consumes a line below the toolbar at small scales.
  await nextTick()
  scale.value = fittedScale()
  viewport.value?.scrollTo?.({ left: 0, top: 0 })
}
function actualSize() {
  fitting.value = false
  fitColumns.value = 0
  scale.value = 1
}
function resetView() {
  actualSize()
  open.value = new Set()
  query.value = ''
  statusFilter.value = ''
  viewport.value?.scrollTo?.({ left: 0, top: 0 })
  saveGraph()
}
defineExpose({ resetView })

function zoomBy(delta: number) {
  scale.value = Math.min(1.4, Math.max(.12, scale.value + delta))
}
async function centerSelected() {
  const group = focusItems.value.find(item => item.id === props.selected)?.group
    ?? columns.value.flatMap(col => col.rows).find(row => row.kind === 'group' && row.jobs.some(j => j.id === props.selected))?.key
  if (group && !open.value.has(group)) {
    setOpen(group)
    await nextTick()
  }
  graph.value?.querySelector<HTMLElement>('.graph-member[data-selected=true]')?.scrollIntoView?.({ block: 'nearest' })
  const job = props.jobs.find(item => item.id === props.selected)
  const point = job ? positions.value.get(job.name) : undefined
  const view = viewport.value
  if (!point || !view) return
  view.scrollTo?.({
    left: Math.max(0, point.x * scale.value - view.clientWidth / 2 + width.value * scale.value / 2),
    top: Math.max(0, point.y * scale.value - view.clientHeight / 2),
  })
}
function onPointerDown(event: PointerEvent) {
  const target = event.target as HTMLElement | null
  if (event.button !== 0 || target?.closest('button, a, input, select')) return
  const view = viewport.value
  if (!view) return
  dragging.value = true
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
  if (viewport.value?.hasPointerCapture(event.pointerId)) viewport.value.releasePointerCapture(event.pointerId)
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
function onMinimap(event: MouseEvent) {
  const map = event.currentTarget as HTMLElement | null
  const view = viewport.value
  if (!map || !view) return
  const box = map.getBoundingClientRect()
  const x = (event.clientX - box.left) / Math.max(1, box.width)
  const y = (event.clientY - box.top) / Math.max(1, box.height)
  view.scrollTo?.({
    left: Math.max(0, x * boardWidth.value * scale.value - view.clientWidth / 2),
    top: Math.max(0, y * boardHeight.value * scale.value - view.clientHeight / 2),
  })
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
  return { height: `${rowSpan('group', row.jobs.length, true, nodeSpan.value) - 3}px`, marginBottom: '3px' }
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
        <AppSelect
          v-model="statusFilter"
          class="graph-status"
          :label="t('polish.graphStatus')"
          :options="[{ value: '', label: t('redesign.allStatuses') }, ...statuses.map(([value, count]) => ({ value, label: t(`engine.state.${value}`) + ' (' + count + ')' }))]"
        />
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
            :disabled="mode === 'stages' || scale <= .12"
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
            :disabled="mode === 'stages' || (scale === 1 && !fitting)"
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
    <small
      v-if="scale < .7 && mode === 'dag'"
      class="caption"
    >{{ t('ux05.overviewScale') }}</small>
    <div class="graph-canvas">
      <div
        ref="viewport"
        class="graph-viewport"
        :data-view="mode"
        :data-compact-nodes="width < 188"
        :data-compact-scale="mode === 'dag' && scale < .7"
        :data-fitting="mode === 'dag' && fitting"
        :data-centered="boardFits"
        tabindex="0"
        :aria-label="t('engine.graph')"
        :data-dragging="dragging"
        @keydown="onKey"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @scroll="rememberPan"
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
              stroke-width="1.65"
              :marker-end="`url(#${marker})`"
            />
          </svg>
          <div
            class="graph-columns"
            :data-folded="folded"
            :style="{ gap: gap + 'px', rowGap: rowGap + 'px', width: mode === 'dag' ? boardWidth + 'px' : undefined }"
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
                    <StatusIcon
                      :status="row.jobs[0].status"
                      :size="mode === 'dag' && !fitting ? 17 : 12"
                    />
                    <span><strong :title="row.jobs[0].display_name || row.jobs[0].name">{{ row.jobs[0].display_name || row.jobs[0].name }}</strong><small :title="stateLabel(row.jobs[0])">{{ stateLabel(row.jobs[0]) }}</small><small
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
                      <StatusIcon
                        :status="tone(row.jobs)"
                        :size="mode === 'dag' && !fitting ? 17 : 12"
                      />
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
      </div>
      <button
        v-if="mode === 'dag' && jobs.length > 8"
        type="button"
        class="graph-minimap"
        :aria-label="t('ux05.graphMinimap')"
        @click="onMinimap"
      >
        <span
          v-for="job in jobs"
          :key="job.id"
          class="graph-minimap-node"
          :data-status="job.status"
          :data-selected="job.id === selected"
          :style="minimapStyle(job.name)"
        />
      </button>
    </div>
  </section>
</template>
