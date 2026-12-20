<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { getJSON } from '../api/client'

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
const cursor = ref('')
const nextCursor = ref('')
function resultLabel(value: string) {
  const key = 'access.results.' + value
  const translated = t(key)
  return translated === key ? value : translated
}

async function load(append = false) {
  if (pending.value) return
  pending.value = true
  failed.value = false
  denied.value = false
  try {
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
    for (const key of ['from', 'to']) if (filters[key]) query.set(key, new Date(filters[key]).toISOString())
    if (append && cursor.value) query.set('cursor', cursor.value)
    const res = await getJSON<{ items: Record<string, string>[]; next_cursor?: string }>(auditPath.value + '?' + query)
    if (res.status === 200 && Array.isArray(res.body?.items)) {
      items.value = append ? items.value.concat(res.body.items) : res.body.items
      nextCursor.value = res.body.next_cursor || ''
      cursor.value = nextCursor.value
    } else if (res.status === 403) denied.value = true
    else failed.value = true
  } catch {
    failed.value = true
  } finally {
    pending.value = false
    loaded.value = true
  }
}
async function exportCSV() {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
  for (const key of ['from', 'to']) if (filters[key]) query.set(key, new Date(filters[key]).toISOString())
  query.set('export', 'csv')
  query.set('limit', '1000')
  const response = await fetch(auditPath.value + '?' + query, { credentials: 'same-origin' })
  if (!response.ok) {
    failed.value = true
    return
  }
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = 'audit.csv'
  link.click()
  URL.revokeObjectURL(url)
}
onMounted(load)
</script>
<template>
  <section
    class="admin-page"
    :aria-busy="pending"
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
          class="app-control"
          :type="['from', 'to'].includes(field) ? 'datetime-local' : 'search'"
        >
      </label>
      <AppButton
        type="submit"
        :pending="pending"
      >
        {{ t('access.filter') }}
      </AppButton>
      <AppButton
        type="button"
        variant="secondary"
        :pending="pending"
        @click="exportCSV"
      >
        {{ t('access.export') }}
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
      <table class="recent-table">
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
            <td>{{ row.actor_id || '—' }}</td>
            <td>{{ row.action }}</td>
            <td>{{ row.scope || '—' }}</td>
            <td>{{ resultLabel(row.result) }}</td>
            <td>{{ row.request_id || '—' }}</td>
          </tr>
        </tbody>
      </table>
      <AppButton
        v-if="nextCursor"
        variant="secondary"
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
td { overflow-wrap: anywhere; }
</style>
