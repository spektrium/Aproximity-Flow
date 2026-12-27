<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import AuthGate from '../components/AuthGate.vue'
import PageHeader from '../components/PageHeader.vue'
import { apiCode, listProjects, type Project } from '../api/identity'
import { listAccessibleHistory, type HistoryRun } from '../api/history'
import { useIdentityText } from '../composables/identityText'
import StatusBadge from '../components/StatusBadge.vue'

import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText } = useIdentityText()
const items = ref<Project[]>([])
const lastRuns = ref(new Map<string, HistoryRun>())
const workspace = useWorkspaceStore()
const scoped = computed(() => items.value)
const search = ref('')
const role = ref('')
const roles = computed(() => [...new Set(scoped.value.map(p => p.role))])
const visible = computed(() => scoped.value.filter(p =>
  (!role.value || p.role === role.value) &&
  (p.name + ' ' + p.slug + ' ' + p.organization_name).toLowerCase().includes(search.value.trim().toLowerCase())))
function clear() { search.value = ''; role.value = '' }
const createTarget = computed(() => workspace.unambiguousManageable())
const duplicates = computed(() => new Set(items.value.filter((item, _, all) => all.some(other => other.id !== item.id && other.name === item.name)).map(item => item.name)))
watch(() => workspace.organizations.length, clear)
const loading = ref(true)
const error = ref('')

onMounted(() => {
  void refresh()
})

async function refresh() {
  loading.value = true
  error.value = ''
  lastRuns.value = new Map()
  try {
    const result = await listProjects()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
      const orgIDs = [...new Set(result.body.items.map(item => item.organization_id))]
      if (orgIDs.length) {
        const history = await listAccessibleHistory(orgIDs, new URLSearchParams({ days: '30' }))
        if (history.status === 200) {
          const latest = new Map<string, HistoryRun>()
          for (const run of history.items) {
            if (run.project_id && !latest.has(run.project_id)) latest.set(run.project_id, run)
          }
          lastRuns.value = latest
        }
      }
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    loading.value = false
  }
}

function projectMeta(item: Project) {
  if (duplicates.value.has(item.name)) return item.organization_name + ' / ' + item.slug
  return item.slug === item.name ? '' : item.slug
}
</script>

<template>
  <AuthGate>
    <section>
      <PageHeader
        :title="t('identity.projectsTitle')"
        :summary="t('identity.projectsSummary')"
      >
        <RouterLink
          v-if="createTarget"
          class="btn"
          data-variant="secondary"
          :to="{ name: 'project-import', query: { organization: createTarget.id } }"
        >{{ t('git.importTitle') }}</RouterLink>
        <RouterLink
          v-else-if="workspace.manageable.length > 1"
          class="btn"
          data-variant="secondary"
          to="/projects/import"
        >{{ t('git.importTitle') }}</RouterLink>
        <RouterLink
          v-if="createTarget"
          class="btn"
          data-variant="primary"
          :to="{ name: 'organization', params: { id: createTarget.id }, hash: '#project-name' }"
        >
          <AppIcon name="plus" />{{ t('dashboard.newProject') }}
        </RouterLink>
        <RouterLink
          v-else-if="workspace.manageable.length > 1"
          class="btn"
          data-variant="primary"
          to="/organizations"
        >
          <AppIcon name="plus" />{{ t('dashboard.newProject') }}
        </RouterLink>
      </PageHeader>
      <div
        v-if="scoped.length"
        class="ux-tools"
      >
        <input
          v-model="search"
          class="app-control"
          type="search"
          :placeholder="t('ux.projectSearch')"
          :aria-label="t('ux.projectSearch')"
        >
        <select
          v-model="role"
          class="app-control"
          :aria-label="t('identity.role')"
        >
          <option value="">
            {{ t('identity.role') }} · {{ t('ux.all') }}
          </option>
          <option
            v-for="item in roles"
            :key="item"
            :value="item"
          >
            {{ t('identity.roles.' + item) }}
          </option>
        </select>
        <span role="status">{{ visible.length }} / {{ scoped.length }}</span>
        <button
          v-if="search || role"
          class="btn"
          type="button"
          @click="clear"
        >
          {{ t('ux.reset') }}
        </button>
      </div>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }} <button
          class="btn"
          type="button"
          @click="refresh"
        >
          {{ t('status.refresh') }}
        </button>
      </p>
      <SkeletonBlock v-if="loading || !workspace.ready" />
      <p
        v-else-if="visible.length === 0 && !error"
        class="summary"
      >
        {{ t(scoped.length ? 'ux.none' : 'ux05.noProjects') }}
      </p>
      <ul
        v-else-if="visible.length"
        class="panel projects-list"
      >
        <li
          v-for="item in visible"
          :key="item.id"
        >
          <RouterLink :to="{name:'project', params:{id:item.id}}">
            <AppIcon name="folder" />
            <span><strong>{{ item.name }}</strong><small v-if="projectMeta(item)">{{ projectMeta(item) }}</small></span>
          </RouterLink>
          <span class="project-last-run">
            <StatusBadge
              v-if="lastRuns.get(item.id)"
              :status="lastRuns.get(item.id)!.status"
            />
            <small v-else>{{ t('ux05.lastRun') }} · —</small>
          </span>
          <span>{{ t('identity.roles.' + item.role) }}</span>
          <RouterLink
            :to="{name:'project-settings', params:{id:item.id}}"
            :aria-label="item.name + ' · ' + t('identity.settings')"
          >{{ t('identity.settings') }}</RouterLink>
        </li>
      </ul>
    </section>
  </AuthGate>
</template>

<style scoped>
.projects-list { list-style: none; margin-top: 12px; padding: 0 16px; }
.projects-list li { display: grid; grid-template-columns: minmax(0,1fr) minmax(7em,16%) minmax(6em,12%) auto; align-items: center; gap: 12px; padding: 12px 0; overflow-wrap: anywhere; }
.project-last-run { display: flex; align-items: center; gap: 6px; min-width: 0; }
.project-last-run small { color: var(--af-muted); }
.projects-list li + li { border-top: 1px solid var(--af-border); }
.projects-list a { display: flex; align-items: center; gap: 12px; color: var(--af-primary); }
.projects-list small { display:block; color:var(--af-muted); }
@media (max-width: 600px) {
  .projects-list li { grid-template-columns: 1fr auto; }
  .projects-list a:first-child { grid-column: 1/-1; }
  .project-last-run { grid-column: 1; }
}
</style>
