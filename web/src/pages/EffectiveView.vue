<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { getJSON } from '../api/client'
import SkeletonBlock from '../components/SkeletonBlock.vue'
interface Source { group_id?:string; group_name?:string; source:string; role:string; permissions:string[] }
interface Result { organization_id:string; permissions:string[]; catalog:string[]; sources:Source[]; organization_role:string }
const route = useRoute()
const data = ref<Result>()
const failed = ref(false)
const project = String(route.params.id)
onMounted(async () => {
  try {
    const query = typeof route.query.user === 'string' ? '?user='+encodeURIComponent(route.query.user) : ''
    const res = await getJSON<Result>('/api/v1/projects/'+encodeURIComponent(project)+'/access'+query)
    if (res.status === 200) data.value = res.body
    else failed.value = true
  } catch { failed.value = true }
})
</script>
<template>
  <section>
    <h1>{{ $t('access.effective') }}</h1>
    <p
      v-if="failed"
      role="alert"
    >
      {{ $t('access.error') }}
    </p>
    <SkeletonBlock v-else-if="!data" />
    <template v-else>
      <p class="summary">
        {{ $t('access.policy') }}
      </p>
      <div class="sources">
        <span v-if="data.organization_role">{{ $t('access.organization') }} · {{ data.organization_role }}</span>
        <span
          v-for="(s,i) in data.sources"
          :key="i"
        >{{ $t('access.'+s.source) }} <RouterLink
          v-if="s.group_id && data.organization_id"
          :to="'/organizations/'+data.organization_id+'/access/'+s.group_id"
        >{{ s.group_name }}</RouterLink> · {{ s.role }} {{ s.permissions.join(', ') }}</span>
      </div>
      <div class="card">
        <div
          v-for="key in data.catalog"
          :key="key"
          class="permission"
        >
          <code>{{ key }}</code>
          <strong :class="{allowed:data.permissions.includes(key)}">{{ $t(data.permissions.includes(key) ? 'access.allowed' : 'access.denied') }}</strong>
        </div>
      </div>
    </template>
  </section>
</template>
<style scoped>
.sources,.permission { display:flex; gap:8px; flex-wrap:wrap; padding:10px 0 }
.sources span { overflow-wrap:anywhere; padding:6px 10px; background:var(--af-raised); border-radius:6px }
.permission { justify-content:space-between; border-bottom:1px solid var(--af-border); color:var(--af-muted) }
.allowed { color:var(--af-success) }
</style>
