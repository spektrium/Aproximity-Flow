<script setup lang="ts">
import { permissionGroups } from '../composables/permissionGroups'
import PageHeader from '../components/PageHeader.vue'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getJSON } from '../api/client'
import { getProject, type Project } from '../api/identity'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'

interface Source { group_id?: string; group_name?: string; source: string; role: string; permissions: string[] }
interface Result { organization_id: string; permissions: string[]; catalog: string[]; sources: Source[]; organization_role: string }
const { t, te } = useI18n()
const route = useRoute()
const data = ref<Result>()
const project = ref<Project>()
const failed = ref(false)
const loading = ref(true)
const filter = ref('all')
const search = ref('')
const grants = computed(() => new Set(data.value?.permissions ?? []))
const count = computed(() => data.value?.catalog.filter(id => grants.value.has(id)).length ?? 0)
function label(key:string) {
  if (key === 'project.members.manage') return t('ux.members')
  if (key === 'group.manage') return t('ux.groups')
  const path = 'access.' + key.replaceAll('.', '_')
  return te(path) ? t(path) : t('ux.unknown')
}
const groups = computed(() => permissionGroups((data.value?.catalog ?? []).filter(key =>
  (filter.value === 'all' || grants.value.has(key) === (filter.value === 'allowed')) &&
  (label(key) + ' ' + key).toLowerCase().includes(search.value.trim().toLowerCase()))))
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
      <PageHeader
        :title="t('access.effective')"
        :summary="project?.name"
      >
        <strong v-if="data">{{ t('access.allowed') }} · {{ count }} / {{ data.catalog.length }}</strong>
      </PageHeader>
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
        <section class="card">
          <h2>{{ t('ux.origin') }} · {{ route.query.user || t('ux.subject') }}</h2>
          <div class="sources">
            <span v-if="data.organization_role">{{ t('access.organization') }} · {{ data.organization_role }}</span>
            <div
              v-for="(source, index) in data.sources"
              :key="index"
              class="source"
            >
              {{ te('access.' + source.source) ? t('access.' + source.source) : source.source }}
              <RouterLink
                v-if="source.group_id && data.organization_id"
                :to="'/organizations/' + data.organization_id + '/access/' + source.group_id"
              >{{ source.group_name }}</RouterLink>
              · {{ source.role }}
              <details v-if="source.permissions?.length">
                <summary>{{ t('identity.permissions') }} ({{ source.permissions.length }})</summary>
                <div
                  v-for="key in source.permissions"
                  :key="key"
                >
                  {{ label(key) }} · <code>{{ key }}</code>
                </div>
              </details>
            </div>
          </div>
        </section>
        <div class="ux-tools">
          <input
            v-model="search"
            type="search"
            class="app-control"
            :aria-label="t('access.search')"
            :placeholder="t('access.search')"
          >
          <select
            v-model="filter"
            class="app-control"
            :aria-label="t('identity.permissions')"
          >
            <option value="all">
              {{ t('ux.all') }}
            </option>
            <option value="allowed">
              {{ t('access.allowed') }}
            </option>
            <option value="missing">
              {{ t('ux.missing') }}
            </option>
          </select>
          <button
            v-if="filter !== 'all' || search"
            class="btn"
            @click="filter='all';search=''"
          >
            {{ t('ux.reset') }}
          </button>
        </div>
        <p
          v-if="!groups.length"
          role="status"
        >
          {{ t('ux.none') }}
        </p>
        <section
          v-for="group in groups"
          :key="group.label"
          class="card"
        >
          <h2>{{ t(group.label) }}</h2>
          <div
            v-for="key in group.items"
            :key="key"
            class="permission"
          >
            <div>{{ label(key) }}<code>{{ key }}</code></div>
            <strong :data-allowed="grants.has(key)">{{ grants.has(key) ? '✓ ' + t('access.allowed') : '— ' + t('ux.missing') }}</strong>
          </div>
        </section>
      </template>
    </section>
  </AuthGate>
</template>
<style scoped>
.sources, .permission { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; padding: 10px 0; }
.permission code { display:block; color:var(--af-muted); font-size:12px; }
.sources span, .source { overflow-wrap: anywhere; padding: 6px 10px; background: var(--af-raised); border: 1px solid var(--af-border); border-radius: 6px; }
.permission { overflow-wrap:anywhere; justify-content: space-between; border-bottom: 1px solid var(--af-border); }
.permission strong { color: var(--af-muted); }
.permission strong[data-allowed="true"] { color: var(--af-success); }
</style>
