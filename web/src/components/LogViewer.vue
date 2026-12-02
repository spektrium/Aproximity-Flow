<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { parseAnsi } from '../logs/ansi'

const { t } = useI18n()

const props = defineProps<{
  lines: { number: number; text: string; gap: boolean }[]
  follow: boolean
}>()
const emit = defineEmits<{ follow: [value: boolean]; download: [] }>()
const query = ref('')
const match = ref(0)
const folded = ref(true)
const scroller = ref<HTMLElement | null>(null)
const lineHeight = 20
const windowSize = 40
const start = ref(0)

const visibleLines = computed(() => {
  const groups = new Set<number>()
  let hiding = false
  props.lines.forEach((line, index) => {
    if (line.text.startsWith('::group::')) hiding = true
    if (hiding) groups.add(index)
    if (line.text.startsWith('::endgroup::')) hiding = false
  })
  return props.lines.map((line, index) => ({ ...line, index, hidden: folded.value && groups.has(index) && !line.text.startsWith('::group::') }))
    .filter((line) => !line.hidden)
})

const hits = computed(() => {
  const needle = query.value.trim().toLowerCase()
  if (!needle) return []
  return visibleLines.value.filter((line) => !line.gap && line.text.toLowerCase().includes(needle)).map((line) => line.index)
})

const slice = computed(() => visibleLines.value.slice(start.value, start.value + windowSize))

watch(() => props.lines.length, () => {
  if (props.follow) start.value = Math.max(0, visibleLines.value.length - windowSize)
})

function onScroll() {
  const top = scroller.value?.scrollTop ?? 0
  start.value = Math.min(Math.max(0, Math.floor(top / lineHeight)), Math.max(0, visibleLines.value.length - 1))
}

function jump(next: number) {
  if (!hits.value.length) return
  match.value = (next + hits.value.length) % hits.value.length
  const index = hits.value[match.value] ?? 0
  start.value = Math.max(0, index - 2)
  if (scroller.value) scroller.value.scrollTop = start.value * lineHeight
}
</script>

<template>
  <div class="log-tools">
    <input
      v-model="query"
      class="log-search"
      :aria-label="t('logs.search')"
      @keydown.enter="jump(match + 1)"
    >
    <button
      type="button"
      @click="jump(match - 1)"
    >
      {{ t('logs.prev') }}
    </button>
    <button
      type="button"
      @click="jump(match + 1)"
    >
      {{ t('logs.next') }}
    </button>
    <button
      type="button"
      @click="folded = !folded"
    >
      {{ t('logs.fold') }}
    </button>
    <button
      type="button"
      :aria-pressed="follow"
      @click="emit('follow', !follow)"
    >
      {{ t('logs.follow') }}
    </button>
    <button
      type="button"
      @click="emit('download')"
    >
      {{ t('logs.download') }}
    </button>
  </div>
  <div
    ref="scroller"
    class="log-screen"
    @scroll="onScroll"
  >
    <div :style="{ height: `${visibleLines.length * lineHeight}px` }">
      <div :style="{ transform: `translateY(${start * lineHeight}px)` }">
        <div
          v-for="line in slice"
          :key="line.index"
          class="log-line"
        >
          <span class="log-number">{{ line.gap ? '' : line.number }}</span>
          <span
            v-if="line.gap"
            class="log-gap"
          >{{ t('logs.gap') }} {{ line.number }}</span>
          <span v-else>
            <span
              v-for="(span, index) in parseAnsi(line.text)"
              :key="index"
              :class="span.classes"
            >{{ span.text }}</span>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
