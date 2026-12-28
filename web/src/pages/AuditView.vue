<script setup lang="ts">
import { computed, onBeforeUnmount, watch, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { getJSON, sessionFetch } from '../api/client'

const { t, locale } = useI18n()
const route = useRoute()
const projectID = computed(() => typeof route.params.id === 'string' ? route.params.id : '')
const auditPath = computed(() => projectID.value ? '/api/v1/projects/' + projectID.value + '/audit' : '/api/v1/admin/audit')
const fields = ['actor', 'action', 'scope', 'result', 'from', 'to']
const filters = reactive<Record<string, string>>({})
const items = ref<Record<string, string>[]>([])
const pending = ref(false)
const failed = ref(false)
const denied = ref(false)
const loaded = ref(false)
const csvCursor = ref('')
const exporting = ref(false)
let controller = new AbortController()
let applied = ''
const nextCursor = ref('')
function resultLabel(value: string) {
  const key = 'access.results.' + value
  const translated = t(key)
  return translated === key ? value : translated
}

function queryString() {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, ['from', 'to'].includes(key) ? new Date(value).toISOString() : value)
  }
  return query.toString()
}

async function load(append = false) {
  if (pending.value) return
  const { signal } = controller
  pending.value = true
  failed.value = false
  denied.value = false
  if (!append) {
    items.value = []
    loaded.value = false
    nextCursor.value = ''
    csvCursor.value = ''
  }
  try {
    if (!append) applied = queryString()
    const query = new URLSearchParams(applied)
    if (append && nextCursor.value) query.set('cursor', nextCursor.value)
    const res = await getJSON<{ items: Record<string, string>[]; next_cursor?: string }>(auditPath.value + '?' + query, signal)
    if (signal.aborted) return
    if (res.status === 200 && Array.isArray(res.body?.items)) {
      items.value = append ? items.value.concat(res.body.items) : res.body.items
      nextCursor.value = res.body.next_cursor || ''
    } else if (res.status === 403 || res.status === 404) denied.value = true
    else failed.value = true
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) {
      pending.value = false
      loaded.value = true
    }
  }
}

async function exportCSV() {
  const { signal } = controller
  exporting.value = true
  failed.value = false
  try {
    const query = new URLSearchParams(queryString())
    query.set('export', 'csv')
    query.set('limit', '1000')
    if (csvCursor.value) query.set('cursor', csvCursor.value)
    const response = await sessionFetch(auditPath.value + '?' + query, { credentials: 'same-origin', signal })
    if (signal.aborted) return
    if (response.status === 403 || response.status === 404) {
      denied.value = true
      return
    }
    if (!response.ok || !response.headers.get('Content-Type')?.startsWith('text/csv')) {
      failed.value = true
      return
    }
    const blob = await response.blob()
    if (signal.aborted) return
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'audit.csv'
    link.click()
    URL.revokeObjectURL(url)
    csvCursor.value = response.headers.get('X-Next-Cursor') || ''
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) exporting.value = false
  }
}
watch(filters, () => { csvCursor.value = '' })
watch(auditPath, () => {
  controller.abort()
  controller = new AbortController()
  pending.value = exporting.value = false
  for (const key of fields) delete filters[key]
  void load()
}, { immediate: true })
onBeforeUnmount(() => controller.abort())
</script>
<template>
  <section
    class="admin-page"
    :aria-busy="pending || exporting"
  >
    <header class="page-head">
      <div>
        <h1>{{ t('access.audit') }}</h1>
        <p class="summary">
          {{ projectID ? t('access.projectAuditSummary') : t('access.auditSummary') }}
        </p>
      </div>
    </header>
    <p
      v-if="denied"
      class="alert"
      role="alert"
    >
      {{ t('access.denied') }}
    </p>
    <form
      v-else
      class="form-row"
      @submit.prevent="() => load()"
    >
      <label
        v-for="field in fields"
        :key="field"
      >{{ t('access.' + field) }}
        <input
          v-model="filters[field]"
          :disabled="exporting"
          class="app-control"
          :type="['from', 'to'].includes(field) ? 'datetime-local' : 'search'"
        >
      </label>
      <AppButton
        type="submit"
        :disabled="exporting"
        :pending="pending"
      >
        {{ t('access.filter') }}
      </AppButton>
      <AppButton
        type="button"
        variant="secondary"
        :disabled="pending"
        :pending="exporting"
        @click="exportCSV"
      >
        {{ t(csvCursor ? 'access.exportNext' : 'access.export') }}
      </AppButton>
    </form>
    <p
      v-if="failed && !denied"
      class="alert"
      role="alert"
    >
      {{ t('access.error') }}
      <button
        type="button"
        class="btn"
        data-variant="secondary"
        @click="() => load()"
      >
        {{ t('status.refresh') }}
      </button>
    </p>
    <SkeletonBlock v-else-if="pending && !loaded" />
    <p
      v-else-if="!denied && !items.length"
      class="summary"
    >
      {{ t('access.empty') }}
    </p>
    <div
      v-else-if="!denied"
      class="card table-wrap"
    >
      <table class="recent-table audit-table">
        <thead>
          <tr>
            <th
              v-for="key in ['time', 'actor', 'action', 'scope', 'result', 'request']"
              :key="key"
              scope="col"
            >
              {{ t('access.' + key) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, index) in items"
            :key="row.id || index"
          >
            <td>{{ new Date(row.created_at).toLocaleString(locale) }}</td>
            <td :title="row.actor_id || undefined">
              {{ row.actor_id || '—' }}
            </td>
            <td>{{ row.action }}</td>
            <td :title="row.scope || undefined">
              {{ row.scope || '—' }}
            </td>
            <td>{{ resultLabel(row.result) }}</td>
            <td :title="row.request_id || undefined">
              {{ row.request_id || '—' }}
            </td>
          </tr>
        </tbody>
      </table>
      <AppButton
        v-if="nextCursor"
        variant="secondary"
        :disabled="exporting"
        :pending="pending"
        @click="load(true)"
      >
        {{ t('access.next') }}
      </AppButton>
    </div>
  </section>
</template>
<style scoped>
form { margin-block: 16px; flex-wrap: wrap; align-items: end; }
label { display: grid; gap: 5px; flex: 1; min-width: min(180px, 100%); }
.audit-table { width: 100%; table-layout: fixed; }
.audit-table th:nth-child(1), .audit-table td:nth-child(1) { width: 18%; }
.audit-table th:nth-child(2), .audit-table td:nth-child(2) { width: 22%; }
.audit-table th:nth-child(3), .audit-table td:nth-child(3) { width: 18%; }
.audit-table th:nth-child(4), .audit-table td:nth-child(4) { width: 22%; }
.audit-table th:nth-child(5), .audit-table td:nth-child(5) { width: 8%; }
.audit-table th:nth-child(6), .audit-table td:nth-child(6) { width: 12%; }
td { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
