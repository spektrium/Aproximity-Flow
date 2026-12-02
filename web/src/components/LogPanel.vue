<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import LogViewer from './LogViewer.vue'
import { readLogs, type JobAttempt } from '../api/logs'

const props = defineProps<{ attempts: JobAttempt[] }>()
const { t } = useI18n()
const attemptID = ref('')
const follow = ref(true)
const lines = ref<{ number: number; text: string; gap: boolean }[]>([])
const error = ref('')
let source: EventSource | null = null
let cursor = 0

const attempts = computed(() => props.attempts)

watch(attemptID, () => {
  void load()
})

watch(attempts, (items) => {
  if (!attemptID.value && items.length) attemptID.value = items[items.length - 1]?.id ?? ''
}, { immediate: true })

watch(follow, () => connect())

onUnmounted(() => source?.close())

async function load() {
  source?.close()
  lines.value = []
  cursor = 0
  error.value = ''
  if (!attemptID.value) return
  const result = await readLogs(attemptID.value, 0)
  if (result.status !== 200 || !result.body) {
    error.value = t('logs.failed')
    return
  }
  append(result.body.chunks, result.body.gaps)
  cursor = result.body.next
  if (follow.value) connect()
}

function append(chunks: { sequence: number; text: string }[], gaps: { before: number }[]) {
  const gapBefore = new Set(gaps.map((gap) => gap.before))
  for (const chunk of chunks) {
    if (gapBefore.has(chunk.sequence)) lines.value.push({ number: chunk.sequence, text: '', gap: true })
    if (lines.value.some((line) => !line.gap && line.number === chunk.sequence)) continue
    lines.value.push({ number: chunk.sequence, text: chunk.text, gap: false })
  }
}

function connect() {
  source?.close()
  if (!follow.value || !attemptID.value) return
  source = new EventSource(`/api/v1/attempts/${attemptID.value}/logs/stream?after=${cursor}`)
  source.addEventListener('gap', (event) => {
    const body = JSON.parse((event as MessageEvent).data) as { before: number }
    if (!lines.value.some((line) => line.gap && line.number === body.before)) {
      lines.value.push({ number: body.before, text: '', gap: true })
    }
  })
  source.onmessage = (event) => {
    const chunk = JSON.parse(event.data) as { sequence: number; text: string }
    if (lines.value.some((line) => !line.gap && line.number === chunk.sequence)) return
    lines.value.push({ number: chunk.sequence, text: chunk.text, gap: false })
    cursor = chunk.sequence
  }
  source.onerror = () => {
    error.value = t('logs.reconnect')
  }
}

function download() {
  if (!attemptID.value) return
  window.location.href = `/api/v1/attempts/${attemptID.value}/logs?download=1`
}
</script>

<template>
  <section class="log-panel">
    <header class="log-tools">
      <label for="attempt-select">{{ t('logs.attempt') }}</label>
      <select
        id="attempt-select"
        v-model="attemptID"
      >
        <option
          v-for="attempt in attempts"
          :key="attempt.id"
          :value="attempt.id"
        >
          {{ attempt.number }} · {{ attempt.status }}
        </option>
      </select>
    </header>
    <p
      v-if="error"
      class="caption"
    >
      {{ error }}
    </p>
    <p
      v-if="!attempts.length"
      class="summary"
    >
      {{ t('logs.empty') }}
    </p>
    <LogViewer
      v-else
      :lines="lines"
      :follow="follow"
      @follow="follow = $event"
      @download="download"
    />
  </section>
</template>
