<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { getJSON } from '../api/client'

const { t, locale } = useI18n()
const fields = ['actor', 'action', 'scope', 'result', 'from', 'to']
const filters = reactive<Record<string, string>>({})
const items = ref<Record<string, string>[]>([])
const pending = ref(false)
const failed = ref(false)
const loaded = ref(false)

async function load() {
  if (pending.value) return
  pending.value = true
  failed.value = false
  try {
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
    for (const key of ['from', 'to']) if (filters[key]) query.set(key, new Date(filters[key]).toISOString())
    const res = await getJSON<{ items: Record<string, string>[] }>('/api/v1/admin/audit?' + query)
    if (res.status === 200 && Array.isArray(res.body?.items)) items.value = res.body.items
    else failed.value = true
  } catch {
    failed.value = true
  } finally {
    pending.value = false
    loaded.value = true
  }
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
          {{ t('access.auditSummary') }}
        </p>
      </div>
    </header>
    <form
      class="form-row"
      @submit.prevent="load"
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
    </form>
    <p
      v-if="failed"
      class="alert"
      role="alert"
    >
      {{ t('access.error') }}
      <button
        type="button"
        class="btn"
        data-variant="secondary"
        @click="load"
      >
        {{ t('status.refresh') }}
      </button>
    </p>
    <SkeletonBlock v-else-if="pending && !loaded" />
    <p
      v-else-if="!items.length"
      class="summary"
    >
      {{ t('access.empty') }}
    </p>
    <div
      v-else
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
            <td>{{ row.result }}</td>
            <td>{{ row.request_id || '—' }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
<style scoped>
form { margin-block: 16px; flex-wrap: wrap; align-items: end; }
label { display: grid; gap: 5px; flex: 1; min-width: min(180px, 100%); }
td { overflow-wrap: anywhere; }
</style>
