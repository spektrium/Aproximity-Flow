<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { parseAnsi } from '../logs/ansi'
import AppIcon from './AppIcon.vue'

const { t } = useI18n()
const props = defineProps<{ lines: { number: number; text: string; gap: boolean }[]; follow: boolean; download?: string }>()
const emit = defineEmits<{ follow: [value: boolean] }>()
const query = ref('')
const match = ref(-1)
const folded = ref(true)
const scroller = ref<HTMLElement>()
const rowHeight = 20
const visibleCount = 40
const start = ref(0)

const visible = computed(() => {
  let group = false
  return props.lines.filter(line => {
    if (line.gap) {
      group = false
      return true
    }
    if (line.text.startsWith('::group::')) {
      group = true
      return true
    }
    if (line.text.startsWith('::endgroup::')) {
      group = false
      return !folded.value
    }
    return !folded.value || !group
  })
})
const hits = computed(() => {
  const text = query.value.trim().toLowerCase()
  if (!text) return []
  return visible.value.flatMap((line, index) => !line.gap && parseAnsi(line.text).some(span => span.text.toLowerCase().includes(text)) ? [index] : [])
})
const activeMatch = computed(() => hits.value[match.value])
const slice = computed(() => visible.value.slice(start.value, start.value + visibleCount))

watch([() => visible.value.length, () => props.follow], async () => {
  await nextTick()
  if (props.follow && scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
  readPosition()
}, { flush: 'post', immediate: true })
watch(query, () => { match.value = -1 })

function readPosition() {
  const top = scroller.value?.scrollTop ?? 0
  start.value = Math.max(0, Math.floor(top / rowHeight) - 2)
}

function jump(direction: number) {
  if (!hits.value.length || !scroller.value) return
  emit('follow', false)
  const base = match.value === -1 && direction === -1 ? 0 : match.value
  match.value = (base + direction + hits.value.length) % hits.value.length
  scroller.value.scrollTop = Math.max(0, activeMatch.value! - 2) * rowHeight
  readPosition()
}

function stopFollowing() {
  if (props.follow) emit('follow', false)
}
</script>

<template>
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
    <button
      type="button"
      class="icon-button"
      :title="t('logs.prev')"
      :aria-label="t('logs.prev')"
      :disabled="!hits.length"
      @click="jump(-1)"
    >
      <AppIcon
        name="chevron"
        class="log-up"
        :size="14"
      />
    </button>
    <button
      type="button"
      class="icon-button"
      :title="t('logs.next')"
      :aria-label="t('logs.next')"
      :disabled="!hits.length"
      @click="jump(1)"
    >
      <AppIcon
        name="down"
        :size="14"
      />
    </button>
    <slot />
    <button
      type="button"
      class="log-option"
      :aria-pressed="folded"
      @click="folded = !folded"
    >
      {{ t('logs.fold') }}
    </button>
    <button
      type="button"
      class="log-option"
      :aria-pressed="follow"
      @click="emit('follow', !follow)"
    >
      {{ t('logs.follow') }}
    </button>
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
  </div>
  <div
    ref="scroller"
    class="log-screen"
    tabindex="0"
    :aria-label="t('engine.logs')"
    @scroll="readPosition"
    @wheel.passive="stopFollowing"
    @touchmove.passive="stopFollowing"
    @keydown.page-up="stopFollowing"
  >
    <div :style="{ height: `${visible.length * rowHeight}px` }">
      <div :style="{ transform: `translateY(${start * rowHeight}px)` }">
        <div
          v-for="(line, index) in slice"
          :key="start + index"
          class="log-line"
          :data-match="start + index === activeMatch"
        >
          <span class="log-number">{{ line.gap ? '' : line.number }}</span>
          <span
            v-if="line.gap"
            class="log-gap"
          >{{ t('logs.gap') }} {{ line.number }}</span>
          <span v-else>
            <span
              v-for="(span, part) in parseAnsi(line.text)"
              :key="part"
              :class="span.classes"
            >{{ span.text }}</span>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
