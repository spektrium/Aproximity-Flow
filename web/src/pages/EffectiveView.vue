<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getJSON } from '../api/client'
import { getProject, type Project } from '../api/identity'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'

interface Source { group_id?: string; group_name?: string; source: string; role: string; permissions: string[] }
interface Result { organization_id: string; permissions: string[]; catalog: string[]; sources: Source[]; organization_role: string }
const { t } = useI18n()
const route = useRoute()
const data = ref<Result>()
const project = ref<Project>()
const failed = ref(false)
const loading = ref(true)
let generation = 0

watch(() => [route.params.id, route.query.user], () => { void load() }, { immediate: true })

async function load() {
  const current = ++generation
  const id = String(route.params.id || '')
  data.value = undefined
  project.value = undefined
  failed.value = false
  loading.value = true
  try {
    const query = typeof route.query.user === 'string' ? '?user=' + encodeURIComponent(route.query.user) : ''
    const [res, details] = await Promise.all([
      getJSON<Result>('/api/v1/projects/' + encodeURIComponent(id) + '/access' + query),
      getProject(id),
    ])
    if (current !== generation) return
    if (details.status === 200) project.value = details.body.project
    if (res.status === 200) data.value = res.body
    else failed.value = true
  } catch {
    if (current === generation) failed.value = true
  } finally {
    if (current === generation) loading.value = false
  }
}
</script>
<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="loading"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('access.effective') }}</h1>
          <p class="summary">
            {{ project?.name || t('access.policy') }}
          </p>
        </div>
      </header>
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
      <SkeletonBlock v-else-if="loading || !data" />
      <template v-else>
        <p class="summary">
          {{ t('access.policy') }}
        </p>
        <div class="sources">
          <span v-if="data.organization_role">{{ t('access.organization') }} · {{ data.organization_role }}</span>
          <span
            v-for="(source, index) in data.sources"
            :key="index"
          >
            {{ t('access.' + source.source) }}
            <RouterLink
              v-if="source.group_id && data.organization_id"
              :to="'/organizations/' + data.organization_id + '/access/' + source.group_id"
            >{{ source.group_name }}</RouterLink>
            · {{ source.role }}
          </span>
        </div>
        <div class="card">
          <div
            v-for="key in data.catalog"
            :key="key"
            class="permission"
          >
            <code>{{ key }}</code>
            <strong :data-allowed="data.permissions.includes(key)">{{ t(data.permissions.includes(key) ? 'access.allowed' : 'access.denied') }}</strong>
          </div>
        </div>
      </template>
    </section>
  </AuthGate>
</template>
<style scoped>
.sources, .permission { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; padding: 10px 0; }
.sources span { overflow-wrap: anywhere; padding: 6px 10px; background: var(--af-raised); border: 1px solid var(--af-border); border-radius: 6px; }
.permission { justify-content: space-between; border-bottom: 1px solid var(--af-border); }
.permission strong { color: var(--af-muted); }
.permission strong[data-allowed="true"] { color: var(--af-success); }
</style>
