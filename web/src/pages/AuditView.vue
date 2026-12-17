<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import AppButton from '../components/AppButton.vue'
import { getJSON } from '../api/client'
const fields = ['actor','action','scope','result','from','to']
const filters = reactive<Record<string,string>>({})
const items = ref<Record<string,string>[]>([])
const pending = ref(false)
const failed = ref(false)
async function load() {
  if (pending.value) return
  pending.value = true
  failed.value = false
  items.value = []
  try {
    const query = new URLSearchParams(filters)
    for (const key of ['from','to']) if (filters[key]) query.set(key,new Date(filters[key]).toISOString())
    const res = await getJSON<{items: Record<string,string>[]}>('/api/v1/admin/audit?' + query)
    if (res.status === 200) items.value = res.body.items
    else failed.value = true
  } catch { failed.value = true } finally { pending.value = false }
}
onMounted(load)
</script>
<template>
  <section :aria-busy="pending">
    <h1>{{ $t('access.audit') }}</h1>
    <form
      class="form-row"
      @submit.prevent="load"
    >
      <label
        v-for="field in fields"
        :key="field"
      >{{ $t('access.'+field) }}
        <input
          v-model="filters[field]"
          class="app-control"
          :type="['from','to'].includes(field) ? 'datetime-local' : 'search'"
        >
      </label>
      <AppButton
        type="submit"
        :pending="pending"
      >
        {{ $t('access.filter') }}
      </AppButton>
    </form>
    <p
      v-if="failed"
      role="alert"
    >
      {{ $t('access.error') }}
    </p>
    <p v-else-if="!items.length && !pending">
      {{ $t('access.empty') }}
    </p>
    <div
      v-else
      class="card"
      style="overflow:auto"
    >
      <table>
        <thead>
          <tr>
            <th
              v-for="key in ['time','actor','action','scope','result','request']"
              :key="key"
            >
              {{ $t('access.'+key) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row,index) in items"
            :key="index"
          >
            <td>{{ new Date(row.created_at).toLocaleString($i18n.locale) }}</td>
            <td>{{ row.actor_id || '—' }}</td><td>{{ row.action }}</td><td>{{ row.scope }}</td><td>{{ row.result }}</td><td>{{ row.request_id }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
<style scoped>
form { margin-block:16px; flex-wrap:wrap; }
label { display:grid; gap:5px; flex:1; min-width:130px }
td,th { padding:10px; text-align:start; border-bottom:1px solid var(--af-border); white-space:nowrap }
</style>
