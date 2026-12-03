<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import LogViewer from './LogViewer.vue'
import { logDownloadURL, readLogs, type JobAttempt, type LogChunk } from '../api/logs'

const props = withDefaults(defineProps<{ attempts: JobAttempt[]; showAttemptSelector?: boolean }>(), { showAttemptSelector: true })
const { t } = useI18n()
const attemptID = defineModel<string>('attemptId', { default: '' })
const follow = ref(true)
const lines = ref<{ number: number; text: string; gap: boolean }[]>([])
const error = ref('')
const loading = ref(false)
const current = computed(() => props.attempts.find(attempt => attempt.id === attemptID.value))
const active = computed(() => ['leased', 'running'].includes(current.value?.status ?? ''))
let stream: EventSource | null = null
let revision = 0
let cursor = 0
let number = 0
let partial = false
let gapBefore = 0

watch(() => props.attempts, items => {
  if (!items.some(item => item.id === attemptID.value)) attemptID.value = items.at(-1)?.id ?? ''
}, { immediate: true })
watch(attemptID, reload, { immediate: true })
watch(active, () => {
  if (!loading.value && current.value) {
    closeStream()
    void sync(attemptID.value, revision)
  }
})
onUnmounted(() => {
  revision++
  closeStream()
})

function closeStream() {
  stream?.close()
  stream = null
}

function reload() {
  revision++
  closeStream()
  lines.value = []
  cursor = 0
  number = 0
  partial = false
  gapBefore = 0
  error.value = ''
  if (attemptID.value) void sync(attemptID.value, revision)
}

function append(chunk: LogChunk) {
  if (chunk.sequence <= cursor) return
  if (gapBefore === chunk.sequence) {
    lines.value.push({ number: chunk.sequence, text: '', gap: true })
    partial = false
  }
  const pieces = chunk.text.split('\n')
  if (partial) {
    const last = lines.value.at(-1)
    if (last) last.text += pieces.shift() ?? ''
  }
  const complete = chunk.text.endsWith('\n')
  if (complete) pieces.pop()
  for (const piece of pieces) lines.value.push({ number: ++number, text: piece.replace(/\r$/, ''), gap: false })
  partial = !complete
  cursor = chunk.sequence
  gapBefore = 0
}

async function sync(id: string, generation: number) {
  loading.value = true
  error.value = ''
  try {
    let next = cursor
    let previous: number
    do {
      previous = next
      const result = await readLogs(id, next)
      if (generation !== revision) return
      if (result.status !== 200 || !result.body) throw new Error('logs')
      const gaps = new Set(result.body.gaps.map(gap => gap.before))
      for (const chunk of result.body.chunks) {
        if (gaps.has(chunk.sequence)) gapBefore = chunk.sequence
        append(chunk)
      }
      next = result.body.next
    } while (next > previous)
    if (active.value) connect(id)
  } catch {
    if (generation === revision) error.value = 'logs.failed'
  } finally {
    if (generation === revision) loading.value = false
  }
}

function connect(id: string) {
  const connection = new EventSource(`/api/v1/attempts/${id}/logs/stream?after=${cursor}`)
  stream = connection
  connection.onopen = () => { if (stream === connection) error.value = '' }
  connection.onerror = () => {
    if (stream !== connection) return
    connection.close()
    stream = null
    error.value = 'logs.reconnect'
    window.setTimeout(() => {
      if (active.value && attemptID.value === id) connect(id)
    }, 1000)
  }
  connection.addEventListener('gap', event => {
    if (stream === connection) gapBefore = (JSON.parse((event as MessageEvent).data) as { before: number }).before
  })
  connection.onmessage = event => {
    if (stream !== connection) return
    const chunk = JSON.parse(event.data) as LogChunk
    if (chunk.sequence > cursor + 1) gapBefore = chunk.sequence
    append(chunk)
  }
}
</script>

<template>
  <section
    class="log-panel"
    :aria-busy="loading"
  >
    <p
      v-if="!attempts.length"
      class="summary log-empty"
    >
      {{ t('logs.empty') }}
    </p>
    <template v-else>
      <p
        v-if="error"
        class="caption log-message"
        role="status"
      >
        {{ t(error) }}
        <button
          v-if="error === 'logs.failed'"
          type="button"
          class="link-button"
          @click="reload"
        >
          {{ t('status.refresh') }}
        </button>
      </p>
      <LogViewer
        :key="attemptID"
        :lines="lines"
        :follow="follow"
        :download="attemptID ? logDownloadURL(attemptID) : ''"
        @follow="follow = $event"
      >
        <label
          v-if="showAttemptSelector"
          class="attempt-control"
        >
          <span>{{ t('logs.attempt') }}</span>
          <select
            v-model="attemptID"
            class="app-control"
          >
            <option
              v-for="attempt in attempts"
              :key="attempt.id"
              :value="attempt.id"
            >
              {{ attempt.number }} · {{ t(`engine.state.${attempt.status}`) }}
            </option>
          </select>
        </label>
      </LogViewer>
      <p
        v-if="!loading && !error && !lines.length"
        class="caption log-message"
      >
        {{ t('logs.noOutput') }}
      </p>
    </template>
  </section>
</template>
