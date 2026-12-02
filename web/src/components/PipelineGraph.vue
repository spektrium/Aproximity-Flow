<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { JobRun } from '../api/engine'
import { elapsedSeconds, formatDuration } from '../composables/runTime'
import AppIcon from './AppIcon.vue'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ stages: string[]; jobs: JobRun[]; selected: string; writable: boolean; pending: boolean }>()
defineEmits<{ select: [id: string]; play: [id: string] }>()
const { t, locale } = useI18n()
const viewport = ref<HTMLElement>()
const available = ref(0)
const scale = ref(1)
const gap = 34
const rowHeight = 43
const header = 38
const width = computed(() => Math.max(168, Math.min(290, Math.floor((available.value - 2 * gap - (props.stages.length - 1) * gap) / Math.max(1, props.stages.length)))))
const groups = computed(() => props.stages.map(name => ({
  name,
  jobs: props.jobs.filter(job => job.stage === name),
})).filter(group => group.jobs.length))
const positions = computed(() => {
  const nodes = new Map<string, { x: number; y: number; stage: number }>()
  groups.value.forEach((stage, column) => stage.jobs.forEach((job, row) => {
    nodes.set(job.name, { x: column * (width.value + gap), y: header + row * rowHeight + 18, stage: column })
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
    const x = source.x + width.value - 6
    const right = x + 13
    const end = target.x + 5
    if (source.stage === target.stage) {
      return [`M${x},${source.y} H${right} V${target.y} H${x + 1}`]
    }
    const left = end - 14
    if (target.stage > source.stage + 1 || target.stage < source.stage) {
      return [`M${x},${source.y} H${right} V10 H${left} V${target.y} H${end - 1}`]
    }
    const mid = (x + end) / 2
    return [`M${x},${source.y} C${mid},${source.y} ${mid},${target.y} ${end - 1},${target.y}`]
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
  scale.value = Math.max(.72, Math.min(1, (available.value - 24) / boardWidth.value))
  viewport.value?.scrollTo({ left: 0, top: 0 })
}
</script>

<template>
  <div class="pipeline-graph">
    <div
      ref="viewport"
      class="graph-viewport"
      tabindex="0"
      :aria-label="t('engine.graph')"
    >
      <div
        class="graph-board"
        :style="{ width: boardWidth + 'px', minHeight: boardHeight + 'px', zoom: scale }"
      >
        <svg
          class="graph-edges"
          :viewBox="`0 0 ${boardWidth} ${boardHeight}`"
          :width="boardWidth"
          :height="boardHeight"
          aria-hidden="true"
        >
          <defs>
            <marker
              id="pipeline-arrow"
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
                stroke="currentColor"
              />
            </marker>
          </defs>
          <path
            v-for="(edge, index) in edges"
            :key="index"
            :d="edge"
            fill="none"
            stroke="currentColor"
            stroke-width="1.25"
            marker-end="url(#pipeline-arrow)"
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
            :style="{ width: width + 'px' }"
          >
            <h2>
              {{ stage.name }}
              <span :title="t('redesign.stageProgress', { done: stage.jobs.filter(job => job.status === 'succeeded').length, total: stage.jobs.length })">
                {{ stage.jobs.filter(job => job.status === 'succeeded').length }}/{{ stage.jobs.length }}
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
                <span
                  v-if="job.attempts.at(-1)?.finished_at"
                  class="graph-duration"
                >{{ formatDuration(elapsedSeconds(job.attempts.at(-1)?.created_at, job.attempts.at(-1)?.finished_at), locale) }}</span>
              </button>
              <button
                v-if="job.status === 'manual' && writable"
                type="button"
                class="icon-button graph-play"
                :aria-label="t('engine.play')"
                :title="t('engine.play')"
                :disabled="pending"
                @click="$emit('play', job.id)"
              >
                <AppIcon
                  name="play"
                  :size="13"
                />
              </button>
            </article>
          </section>
        </div>
      </div>
    </div>
    <div class="graph-tools">
      <button
        type="button"
        class="icon-button"
        :title="t('redesign.graphFit')"
        :aria-label="t('redesign.graphFit')"
        @click="fit"
      >
        <AppIcon name="fit" />
      </button>
      <button
        type="button"
        class="icon-button"
        :title="t('redesign.zoomIn')"
        :aria-label="t('redesign.zoomIn')"
        :disabled="scale >= 1.4"
        @click="scale = Math.min(1.4, scale + .15)"
      >
        <AppIcon name="plus" />
      </button>
      <button
        type="button"
        class="icon-button"
        :title="t('redesign.zoomOut')"
        :aria-label="t('redesign.zoomOut')"
        :disabled="scale <= .72"
        @click="scale = Math.max(.72, scale - .15)"
      >
        <AppIcon name="minus" />
      </button>
    </div>
  </div>
</template>
