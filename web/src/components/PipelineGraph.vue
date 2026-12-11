<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { JobRun } from '../api/engine'
import { runningDuration, formatDuration } from '../composables/runTime'
import AppIcon from './AppIcon.vue'
import AppButton from './AppButton.vue'
import IconButton from './IconButton.vue'
import { useFullscreen } from '../composables/fullscreen'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ stages: string[]; jobs: JobRun[]; selected: string; writable: boolean; pending: boolean; now: number }>()
defineEmits<{ select: [id: string]; play: [id: string]; retry: [id: string] }>()
const { t, locale } = useI18n()
const marker = useId()
const graph = ref<HTMLElement>()
const { expanded, fallback, toggle } = useFullscreen(graph)
const mode = ref<'dag' | 'stages'>('dag')
const viewport = ref<HTMLElement>()
const available = ref(0)
const scale = ref(1)
const gap = 36
const rowHeight = 44
const header = 37
const width = computed(() => Math.max(168, Math.min(290, Math.floor((available.value - 40 - (groups.value.length - 1) * gap) / Math.max(1, groups.value.length)))))
const groups = computed(() => {
  const stages = new Map(props.stages.map(name => [name, { name, jobs: [] as JobRun[] }]))
  for (const job of props.jobs) stages.get(job.stage)?.jobs.push(job)
  return [...stages.values()].filter(stage => stage.jobs.length)
})
const positions = computed(() => {
  const nodes = new Map<string, { x: number; y: number; stage: number; id: string }>()
  groups.value.forEach((stage, column) => stage.jobs.forEach((job, row) => {
    nodes.set(job.name, { x: column * (width.value + gap), y: header + row * rowHeight + 19, stage: column, id: job.id })
  }))
  return nodes
})
const boardWidth = computed(() => Math.max(width.value, groups.value.length * (width.value + gap) - gap))
const boardHeight = computed(() => header + Math.max(1, ...groups.value.map(group => group.jobs.length)) * rowHeight + 12)
const edges = computed(() => props.jobs.flatMap(job => {
  const target = positions.value.get(job.name)
  if (!target) return []
  return job.needs.flatMap(need => {
    const source = positions.value.get(need)
    if (!source) return []
    const edge = {
      key: need + ':' + job.name,
      selected: job.id === props.selected || source.id === props.selected,
    }
    const x = source.x + width.value - 7
    const right = x + 13
    const end = target.x + 5
    if (source.stage === target.stage) {
      return [{ ...edge, path: `M${x},${source.y} H${right} V${target.y} H${x + 1}` }]
    }
    const left = end - 14
    if (target.stage > source.stage + 1 || target.stage < source.stage) {
      return [{ ...edge, path: `M${x},${source.y} H${right} V7 H${left} V${target.y} H${end - 1}` }]
    }
    const mid = (x + end) / 2
    return [{ ...edge, path: `M${x},${source.y} C${mid},${source.y} ${mid},${target.y} ${end - 1},${target.y}` }]
  })
}))
let observer: ResizeObserver | undefined
onMounted(() => {
  if (!viewport.value) return
  const element = viewport.value
  available.value = element.clientWidth
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(() => { available.value = element.clientWidth })
  observer.observe(element)
})
onUnmounted(() => observer?.disconnect())

function fit() {
  scale.value = Math.max(.32, Math.min(1, (available.value - 44) / boardWidth.value))
  viewport.value?.scrollTo({ left: 0, top: 0 })
}
function finished(jobs: JobRun[]) {
  return jobs.filter(job => ['succeeded', 'failed', 'skipped', 'canceled', 'unknown'].includes(job.status)).length
}
function succeeded(jobs: JobRun[]) {
  return jobs.filter(job => job.status === 'succeeded').length
}
function stageProgress(jobs: JobRun[]) {
  return t('redesign.stageProgress', {
    done: finished(jobs),
    total: jobs.length,
    succeeded: succeeded(jobs),
  })
}
function duration(job: JobRun) {
  const attempt = job.attempts.at(-1)
  return formatDuration(runningDuration(attempt?.created_at, attempt?.finished_at, job.status === 'running', props.now), locale.value)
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
            @click="scale = Math.max(.32, scale - .15)"
          />
          <IconButton
            size="sm"
            icon="plus"
            :label="t('redesign.zoomIn')"
            :disabled="mode === 'stages' || scale >= 1.4"
            @click="scale = Math.min(1.4, scale + .15)"
          />
          <IconButton
            size="sm"
            icon="fit"
            :label="t('redesign.graphFit')"
            :disabled="mode === 'stages'"
            @click="fit"
          />
          <IconButton
            size="sm"
            icon="refresh"
            :label="t('redesign.zoomReset')"
            :disabled="mode === 'stages' || scale === 1"
            @click="scale = 1"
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
    >
      <div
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
            v-for="stage in groups"
            :key="stage.name"
            class="graph-stage"
            :style="mode === 'dag' ? { width: width + 'px' } : undefined"
            :data-complete="stage.jobs.every(job => job.status === 'succeeded')"
          >
            <h2>
              <strong
                class="graph-stage-name"
                :title="stage.name"
              >{{ stage.name }}</strong>
              <span
                :title="stageProgress(stage.jobs)"
                :aria-label="stageProgress(stage.jobs)"
              >
                {{ finished(stage.jobs) }}/{{ stage.jobs.length }}
              </span>
            </h2>
            <article
              v-for="job in stage.jobs"
              :key="job.id"
              class="graph-job"
              :data-selected="job.id === selected"
              :data-status="job.status"
            >
              <button
                type="button"
                class="graph-select"
                :aria-pressed="job.id === selected"
                @click="$emit('select', job.id)"
              >
                <StatusIcon :status="job.status" />
                <span><strong :title="job.name">{{ job.name }}</strong><small>{{ t(`engine.state.${job.status}`) }}</small></span>
                <span class="graph-duration">{{ duration(job) }}</span>
              </button>
              <div
                v-if="writable"
                class="graph-actions"
              >
                <IconButton
                  v-if="job.status === 'manual'"
                  class="graph-play"
                  size="xs"
                  icon="play"
                  :disabled="pending"
                  :label="t('engine.play')"
                  @click="$emit('play', job.id)"
                />
                <IconButton
                  v-if="['failed', 'unknown', 'canceled'].includes(job.status)"
                  class="graph-play"
                  size="xs"
                  icon="refresh"
                  :disabled="pending"
                  :label="t('engine.retry')"
                  @click="$emit('retry', job.id)"
                />
              </div>
            </article>
          </section>
        </div>
      </div>
    </div>
  </section>
</template>
