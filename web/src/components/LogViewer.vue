<script setup lang="ts">
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import { workspacePrefs } from '../features/runWorkspace'
import { useI18n } from 'vue-i18n'
import type { JobAttempt, LogLine } from '../api/logs'
import StatusBadge from './StatusBadge.vue'
import { parseAnsi } from '../logs/ansi'
import { useFullscreen } from '../composables/fullscreen'
import AppIcon from './AppIcon.vue'
import IconButton from './IconButton.vue'

const { t, locale } = useI18n()
const prefs = inject(workspacePrefs, null)
const props = defineProps<{ lines: LogLine[]; follow: boolean; download?: string; jobName: string; attempt?: JobAttempt; copying: boolean }>()
const emit = defineEmits<{ follow: [value: boolean]; copy: [] }>()
const viewer = ref<HTMLElement>()
const { expanded, fallback, toggle } = useFullscreen(viewer)
const scroller = ref<HTMLElement>()
const query = ref('')
const match = ref(-1)
function displayOption(name: 'wrapped' | 'numbered' | 'timestamps', fallback: boolean) {
  const local = ref(fallback)
  return computed({
    get: () => prefs?.value[name] ?? local.value,
    set: value => {
      if (prefs) prefs.value[name] = value
      else local.value = value
    },
  })
}
const numbered = displayOption('numbered', true)
const timestamps = displayOption('timestamps', false)
const hasTimestamps = computed(() => props.lines.some(line => Boolean(line.receivedAt)))
const stamp = computed(() => new Intl.DateTimeFormat(locale.value, { timeStyle: 'medium' }))
let previousTop = 0
let anchor: { key: string | number | bigint; offset: number; left: number } | undefined
let observer: ResizeObserver | undefined
const caseSensitive = ref(false)
const wrapped = displayOption('wrapped', false)
const folded = ref(true)
const groupOverrides = ref(new Map<number, boolean>())
const lineHeight = 20
const groupStart = '::group::'
const groupEnd = '::endgroup::'
const hasGroups = computed(() => props.lines.some(line => line.text.startsWith(groupStart)))

const visible = computed(() => {
  const groups: { hidden: boolean }[] = []
  return props.lines.flatMap(line => {
    if (line.gap) groups.length = 0
    const parentHidden = groups.at(-1)?.hidden ?? false
    if (line.text.startsWith(groupEnd)) {
      groups.pop()
      return []
    }
    const group = line.text.startsWith(groupStart)
    const closed = group && (groupOverrides.value.get(line.number) ?? folded.value)
    if (group) groups.push({ hidden: parentHidden || closed })
    return parentHidden ? [] : [{ ...line, group, closed, text: group ? line.text.slice(groupStart.length) : line.text }]
  })
})
const hits = computed(() => {
  const normalize = (text: string) => caseSensitive.value ? text : text.toLowerCase()
  const text = normalize(query.value.trim())
  if (!text) return []
  return visible.value.flatMap((line, index) => {
    if (line.gap) return []
    const plain = parseAnsi(line.text).map(span => span.text).join('')
    const lineText = normalize(plain)
    const matches: number[] = []
    for (let found = lineText.indexOf(text); found !== -1; found = lineText.indexOf(text, found + text.length)) {
      matches.push(index)
    }
    return matches
  })
})
const activeMatch = computed(() => hits.value[match.value])
const virtualizer = useVirtualizer(computed(() => ({
  count: visible.value.length,
  getScrollElement: () => scroller.value ?? null,
  estimateSize: () => lineHeight,
  initialRect: { width: 680, height: 240 },
  overscan: 8,
  getItemKey: (index: number) => {
    const line = visible.value[index]
    return line?.gap ? `gap-${line.number}` : `line-${line?.number}`
  },
  measureElement: (element: HTMLElement) => wrapped.value ? element.getBoundingClientRect().height || lineHeight : lineHeight,
})))
const rows = computed(() => {
  const virtualRows = virtualizer.value.getVirtualItems()
  if (virtualRows.length || !visible.value.length) return virtualRows
  return visible.value.slice(0, 18).map((_, index) => ({ index, key: index, start: index * lineHeight }))
})
const displayed = computed(() => rows.value.flatMap(row => {
  const line = visible.value[row.index]
  return line ? [{ ...row, line }] : []
}))

function measure(element: unknown) {
  if (element instanceof HTMLElement) virtualizer.value.measureElement(element)
}
function followEnd() {
  if (!props.follow || !scroller.value) return
  scroller.value.scrollTop = scroller.value.scrollHeight
  previousTop = scroller.value.scrollTop
}
watch([() => visible.value.at(-1)?.text, () => visible.value.length, () => props.follow], followEnd, { flush: 'post', immediate: true })
async function remeasure() {
  const el = scroller.value
  if (!el?.clientWidth) return
  const saved = anchor
  virtualizer.value.measure()
  await nextTick()
  if (props.follow) followEnd()
  else if (saved && el.clientHeight) {
    const index = visible.value.findIndex(line => (line.gap ? 'gap-' : 'line-') + line.number === saved.key)
    if (index < 0) return
    const offset = virtualizer.value.getOffsetForIndex(index, 'start')
    if (offset) el.scrollTop = offset[0] + saved.offset
    el.scrollLeft = saved.left
    previousTop = el.scrollTop
  }
}
watch([wrapped, numbered, expanded, timestamps], remeasure, { flush: 'post' })
onMounted(() => {
  if (!scroller.value || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(() => { void remeasure() })
  observer.observe(scroller.value)
})
onUnmounted(() => observer?.disconnect())
function trackScroll() {
  const scrolled = scroller.value
  if (!scrolled?.clientHeight) return
  const top = scrolled.scrollTop
  const row = virtualizer.value.getVirtualItemForOffset(top)
  if (row) anchor = { key: row.key, offset: top - row.start, left: scrolled.scrollLeft }
  if (props.follow && top < previousTop && scrolled.scrollHeight - top - scrolled.clientHeight > 8) emit('follow', false)
  previousTop = top
}
watch([query, caseSensitive, () => hits.value.length], () => { match.value = -1 })

function jump(direction: number) {
  if (!hits.value.length || !scroller.value) return
  emit('follow', false)
  const base = match.value === -1 && direction === -1 ? 0 : match.value
  match.value = (base + direction + hits.value.length) % hits.value.length
  if (activeMatch.value !== undefined) virtualizer.value.scrollToIndex(activeMatch.value, { align: 'center' })
}
function toggleGroups() {
  folded.value = !folded.value
  groupOverrides.value.clear()
}
</script>

<template>
  <div
    ref="viewer"
    class="log-viewer"
    :data-expanded="fallback"
    :aria-label="t('engine.logs')"
  >
    <header
      v-if="expanded"
      class="log-fullscreen-heading"
    >
      <h2 :title="jobName">
        {{ jobName }}
      </h2>
      <template v-if="attempt">
        <StatusBadge :status="attempt.status" />
        <span class="caption">{{ t('logs.attempt') }} #{{ attempt.number }}</span>
      </template>
    </header>
    <div class="log-tools">
      <div
        class="tool-group log-search-group"
        role="group"
        :aria-label="t('logs.search')"
      >
        <label class="log-filter">
          <AppIcon name="search" />
          <input
            v-model="query"
            class="app-control log-search"
            :aria-label="t('logs.search')"
            :placeholder="t('logs.search')"
            @keydown.enter="jump($event.shiftKey ? -1 : 1)"
          >
        </label>
        <button
          type="button"
          class="icon-button case-toggle"
          data-size="sm"
          :title="t('polish.caseSensitive')"
          :aria-label="t('polish.caseSensitive')"
          :aria-pressed="caseSensitive"
          @click="caseSensitive = !caseSensitive"
        >
          Aa
        </button>
        <IconButton
          size="sm"
          icon="up"
          :label="t('logs.prev')"
          :disabled="!hits.length"
          @click="jump(-1)"
        />
        <IconButton
          size="sm"
          icon="bottom"
          :label="t('logs.next')"
          :disabled="!hits.length"
          @click="jump(1)"
        />
        <span
          class="caption log-matches"
          aria-live="polite"
        >{{ query.trim() ? `${match + 1}/${hits.length}` : '' }}</span>
      </div>
      <slot />
      <div
        class="tool-group"
        role="group"
        :aria-label="t('logs.display')"
      >
        <select
          v-if="prefs"
          v-model="prefs.terminal"
          class="log-theme"
          :aria-label="t('ux05.logTheme')"
          :title="t('ux05.logTheme')"
        >
          <option value="app">
            {{ t('ux05.appTheme') }}
          </option>
          <option value="light">
            {{ t('ux05.lightLog') }}
          </option>
          <option value="dark">
            {{ t('ux05.darkLog') }}
          </option>
        </select>
        <IconButton
          v-if="hasGroups"
          size="sm"
          icon="list"
          :label="t('logs.fold')"
          :pressed="folded"
          @click="toggleGroups"
        />
        <IconButton
          size="sm"
          icon="numbers"
          :label="t('logs.lineNumbers')"
          :pressed="numbered"
          @click="numbered = !numbered"
        />
        <IconButton
          v-if="hasTimestamps"
          size="sm"
          icon="clock"
          :label="t('logs.timestamps')"
          :pressed="timestamps"
          @click="timestamps = !timestamps"
        />
        <IconButton
          size="sm"
          icon="wrap"
          :label="t('polish.wrap')"
          :pressed="wrapped"
          @click="wrapped = !wrapped"
        />
        <IconButton
          size="sm"
          icon="bottom"
          :label="t('logs.follow')"
          :pressed="follow"
          @click="emit('follow', !follow)"
        />
      </div>
      <div
        class="tool-group"
        role="group"
        :aria-label="t('logs.export')"
      >
        <IconButton
          size="sm"
          icon="copy"
          :label="t('logs.copy')"
          :disabled="!download"
          :pending="copying"
          @click="emit('copy')"
        />
        <a
          v-if="download"
          :href="download"
          class="icon-button"
          data-size="sm"
          :title="t('logs.download')"
          :aria-label="t('logs.download')"
        ><AppIcon name="download" /></a>
        <IconButton
          size="sm"
          :icon="expanded ? 'minimize' : 'fit'"
          :label="t(expanded ? 'polish.exitFullscreen' : 'polish.fullscreenLogs')"
          :pressed="expanded"
          @click="toggle"
        />
      </div>
    </div>
    <div
      ref="scroller"
      class="log-screen"
      :data-terminal="prefs?.terminal"
      :data-wrap="wrapped"
      tabindex="0"
      :aria-label="t('engine.logs')"
      @scroll.passive="trackScroll"
    >
      <div
        class="log-spacer"
        :style="{ height: `${virtualizer.getTotalSize()}px` }"
      >
        <div
          v-for="row in displayed"
          :key="String(row.key)"
          :ref="measure"
          class="log-line"
          :data-index="row.index"
          :data-match="row.index === activeMatch"
          :data-group="row.line.group"
          :style="{ transform: `translateY(${row.start}px)` }"
        >
          <span
            v-if="numbered"
            class="log-number"
            aria-hidden="true"
          >{{ row.line.gap ? '' : row.line.number }}</span>
          <time
            v-if="timestamps && row.line.receivedAt"
            class="log-time"
            :datetime="row.line.receivedAt"
            :title="t('logs.timestamps')"
          >{{ stamp.format(new Date(row.line.receivedAt)) }}</time>
          <span
            v-if="row.line.gap"
            class="log-gap"
          >{{ t('logs.gap') }} {{ row.line.number }}</span>
          <button
            v-else-if="row.line.group"
            type="button"
            class="log-group-button"
            :aria-expanded="!row.line.closed"
            @click="groupOverrides.set(row.line.number, !row.line.closed)"
          >
            <AppIcon
              :name="row.line.closed ? 'chevron' : 'down'"
              :size="13"
            />{{ row.line.text }}
          </button>
          <span
            v-else
            class="log-text"
          >
            <span
              v-for="(span, part) in parseAnsi(row.line.text)"
              :key="part"
              :class="span.classes"
            >{{ span.text }}</span>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
