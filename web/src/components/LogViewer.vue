<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import { useI18n } from 'vue-i18n'
import { parseAnsi } from '../logs/ansi'
import { useFullscreen } from '../composables/fullscreen'
import AppIcon from './AppIcon.vue'
import IconButton from './IconButton.vue'

const { t } = useI18n()
const props = defineProps<{ lines: { number: number; text: string; gap: boolean }[]; follow: boolean; download?: string }>()
const emit = defineEmits<{ follow: [value: boolean] }>()
const viewer = ref<HTMLElement>()
const { expanded, fallback, toggle } = useFullscreen(viewer)
const scroller = ref<HTMLElement>()
const query = ref('')
const match = ref(-1)
const caseSensitive = ref(false)
const wrapped = ref(false)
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
    return normalize(plain).includes(text) ? [index] : []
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
  if (props.follow && scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
}
watch([() => visible.value.length, () => props.follow], followEnd, { flush: 'post', immediate: true })
watch([wrapped, expanded], async () => {
  await nextTick()
  virtualizer.value.measure()
  followEnd()
})
watch([query, caseSensitive, () => hits.value.length], () => { match.value = -1 })

function jump(direction: number) {
  if (!hits.value.length || !scroller.value) return
  emit('follow', false)
  const base = match.value === -1 && direction === -1 ? 0 : match.value
  match.value = (base + direction + hits.value.length) % hits.value.length
  if (activeMatch.value !== undefined) virtualizer.value.scrollToIndex(activeMatch.value, { align: 'center' })
}
function stopFollowing() {
  if (props.follow) emit('follow', false)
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
    <div class="log-tools">
      <label class="log-filter">
        <AppIcon
          name="search"
          :size="14"
        />
        <input
          v-model="query"
          class="app-control log-search"
          :aria-label="t('logs.search')"
          :placeholder="t('logs.search')"
          @keydown.enter="jump($event.shiftKey ? -1 : 1)"
        >
      </label>
      <span
        v-if="query.trim()"
        class="caption log-matches"
        aria-live="polite"
      >{{ match >= 0 ? match + 1 : 0 }}/{{ hits.length }}</span>
      <div class="tool-group">
        <button
          type="button"
          class="icon-button case-toggle"
          :title="t('polish.caseSensitive')"
          :aria-label="t('polish.caseSensitive')"
          :aria-pressed="caseSensitive"
          @click="caseSensitive = !caseSensitive"
        >
          Aa
        </button>
        <IconButton
          icon="up"
          :label="t('logs.prev')"
          :disabled="!hits.length"
          @click="jump(-1)"
        />
        <IconButton
          icon="bottom"
          :label="t('logs.next')"
          :disabled="!hits.length"
          @click="jump(1)"
        />
      </div>
      <slot />
      <div class="tool-group">
        <IconButton
          icon="list"
          :label="t('logs.fold')"
          :pressed="folded"
          :disabled="!hasGroups"
          @click="toggleGroups"
        />
        <IconButton
          icon="wrap"
          :label="t('polish.wrap')"
          :pressed="wrapped"
          @click="wrapped = !wrapped"
        />
        <IconButton
          icon="bottom"
          :label="t('logs.follow')"
          :pressed="follow"
          @click="emit('follow', !follow)"
        />
      </div>
      <div class="tool-group">
        <a
          v-if="download"
          :href="download"
          class="icon-button"
          :title="t('logs.download')"
          :aria-label="t('logs.download')"
        ><AppIcon
          name="download"
          :size="15"
        /></a>
        <IconButton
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
      :data-wrap="wrapped"
      tabindex="0"
      :aria-label="t('engine.logs')"
      @wheel.passive="stopFollowing"
      @touchmove.passive="stopFollowing"
      @keydown.page-up="stopFollowing"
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
          <span class="log-number">{{ row.line.gap ? '' : row.line.number }}</span>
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
