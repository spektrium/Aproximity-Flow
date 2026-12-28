<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { workspacePrefs } from '../features/runWorkspace'
import { useI18n } from 'vue-i18n'
import AppSelect from './AppSelect.vue'
import LogViewer from './LogViewer.vue'
import { logDownloadURL, readLogs, type JobAttempt, type LogChunk, type LogLine } from '../api/logs'
import { collectLog, LogTooLarge } from '../logs/export'
import { useToasts } from '../stores/toasts'

const prefs = inject(workspacePrefs, null)
const props = withDefaults(defineProps<{ attempts: JobAttempt[]; jobName: string; showAttemptSelector?: boolean }>(), { showAttemptSelector: true })
const { t } = useI18n()
const toasts = useToasts()
const copying = ref(false)
let copyRequest: AbortController | undefined

function cancelCopy() {
  copyRequest?.abort()
  copyRequest = undefined
  copying.value = false
}

async function copyLogs() {
  if (copying.value || !attemptID.value) return
  const request = new AbortController()
  copyRequest = request
  copying.value = true
  let oversized = false
  try {
    if (!navigator.clipboard) throw new Error('clipboard')
    // Start the clipboard operation in the click handler on browsers that
    // require transient activation while the log is fetched.
    const text = collectLog(attemptID.value, request.signal).catch(error => {
      oversized = error instanceof LogTooLarge
      throw error
    })
    if (typeof ClipboardItem !== 'undefined' && navigator.clipboard.write) {
      const blob = text.then(value => new Blob([value], { type: 'text/plain' }))
      void blob.catch(() => {})
      await navigator.clipboard.write([new ClipboardItem({ 'text/plain': blob })])
    } else {
      await navigator.clipboard.writeText(await text)
    }
    if (!request.signal.aborted) {
      toasts.push('success', t('logs.copied'))
    }
  } catch {
    if (!request.signal.aborted) {
      toasts.push('error', t(oversized ? 'logs.copyTooLarge' : 'logs.copyError'))
    }
  } finally {
    if (copyRequest === request) {
      request.abort()
      copyRequest = undefined
      copying.value = false
    }
  }
}
const attemptID = defineModel<string>('attemptId', { default: '' })
const follow = ref(true)
watch(follow, value => { if (prefs) prefs.value.follow = value })
watch(() => prefs?.value.follow, value => { follow.value = value ?? true })
const lines = ref<LogLine[]>([])
const error = ref('')
const loading = ref(false)
const connectionState = ref<'connecting' | 'live' | 'reconnect'>('connecting')
const current = computed(() => props.attempts.find(attempt => attempt.id === attemptID.value))
const attemptOptions = computed(() => props.attempts.map(attempt => ({
  value: attempt.id,
  label: `${attempt.number} · ${t(`engine.state.${attempt.status}`)}`,
})))
const active = computed(() => ['leased', 'running'].includes(current.value?.status ?? ''))
let stream: EventSource | null = null
let historyRequest: AbortController | undefined
let reconnectTimer: number | undefined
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
  if (current.value) {
    closeStream()
    void sync(attemptID.value, revision)
  }
})
onUnmounted(() => {
  cancelCopy()
  revision++
  closeStream()
  historyRequest?.abort()
})

function closeStream() {
  stream?.close()
  stream = null
  window.clearTimeout(reconnectTimer)
}

function reload() {
  cancelCopy()
  follow.value = prefs?.value.follow ?? true
  loading.value = false
  revision++
  closeStream()
  lines.value = []
  cursor = 0
  number = 0
  partial = false
  gapBefore = 0
  error.value = ''
  historyRequest?.abort()
  connectionState.value = 'connecting'
  if (current.value) void sync(current.value.id, revision)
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
    if (last) last.text = (last.text + (pieces.shift() ?? '')).replace(/\r$/, '')
  }
  const complete = chunk.text.endsWith('\n')
  if (complete) pieces.pop()
  for (const piece of pieces) lines.value.push({ number: ++number, text: piece.replace(/\r$/, ''), gap: false, receivedAt: chunk.received_at })
  partial = !complete
  cursor = chunk.sequence
  gapBefore = 0
}

async function sync(id: string, generation: number) {
  historyRequest?.abort()
  const request = new AbortController()
  historyRequest = request
  loading.value = true
  error.value = ''
  try {
    let next = cursor
    let previous: number
    do {
      previous = next
      const result = await readLogs(id, next, request.signal)
      if (generation !== revision || request.signal.aborted) return
      if (result.status !== 200 || !result.body) throw new Error('logs')
      const gaps = new Set(result.body.gaps.map(gap => gap.before))
      for (const chunk of result.body.chunks) {
        if (gaps.has(chunk.sequence)) gapBefore = chunk.sequence
        append(chunk)
      }
      next = result.body.next
    } while (next > previous)
    if (active.value) {
      connectionState.value = 'connecting'
      connect(id)
    }
  } catch {
    if (generation === revision && !request.signal.aborted) error.value = 'logs.failed'
  } finally {
    if (historyRequest === request) {
      historyRequest = undefined
      loading.value = false
    }
  }
}

function connect(id: string, retryDelay = 500) {
  const connection = new EventSource(`/api/v1/attempts/${id}/logs/stream?after=${cursor}`)
  stream = connection
  connection.onopen = () => {
    if (stream !== connection) return
    connectionState.value = 'live'
    retryDelay = 500
  }
  connection.onerror = () => {
    if (stream !== connection) return
    connectionState.value = 'reconnect'
    // Native EventSource reconnects after an interrupted stream. Retry from
    // the same cursor when it closes permanently, for example on a proxy 503.
    if (connection.readyState === EventSource.CLOSED) {
      closeStream()
      reconnectTimer = window.setTimeout(() => connect(id, Math.min(8000, retryDelay * 2)), retryDelay)
    }
  }
  connection.addEventListener('gap', event => {
    if (stream !== connection) return
    try {
      gapBefore = (JSON.parse((event as MessageEvent).data) as { before: number }).before
    } catch {
      error.value = t('logs.reconnect')
    }
  })
  connection.onmessage = event => {
    if (stream !== connection) return
    try {
      const chunk = JSON.parse(event.data) as LogChunk
      if (chunk.sequence > cursor + 1) gapBefore = chunk.sequence
      append(chunk)
    } catch {
      error.value = t('logs.reconnect')
    }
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
      <p
        v-if="active && !error"
        class="log-connection caption"
        :data-state="connectionState"
        role="status"
      >
        {{ t(`logs.${connectionState}`) }}
      </p>
      <LogViewer
        :key="attemptID"
        :lines="lines"
        :follow="follow"
        :download="current ? logDownloadURL(current.id) : ''"
        :job-name="jobName"
        :attempt="current"
        :copying="copying"
        @copy="copyLogs"
        @follow="follow = $event"
      >
        <label
          v-if="showAttemptSelector"
          class="attempt-control"
        >
          <span>{{ t('logs.attempt') }}</span>
          <AppSelect
            v-model="attemptID"
            :label="t('logs.attempt')"
            :options="attemptOptions"
          />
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
