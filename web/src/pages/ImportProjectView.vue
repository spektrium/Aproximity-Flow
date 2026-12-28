<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, listProjects, type Organization, type Project } from '../api/identity'
import { connectManual, importRepositories, listIntegrations, searchRepos, type ImportResult, type GitIntegration, type GitRepo } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText } = useIdentityText()
const manual = ref(false)
const discovering = ref(false)
const outcomes = ref<(ImportResult & { name: string })[]>([])
const route = useRoute()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const integrations = ref<GitIntegration[]>([])
const projects = ref<Project[]>([])
const repos = ref<GitRepo[]>([])
const organizationID = ref('')
const integrationID = ref('')
const projectID = ref('')
const query = ref('')
const orgFilter = ref('')
const visibility = ref('')
const archived = ref('')
const page = ref(1)
const pageSize = ref(50)
const total = ref(0)
const selected = ref<string[]>([])
const error = ref('')
const notice = ref('')
const loaded = ref(false)
const pending = ref('')
const manualURL = ref('')
const manualName = ref('')
const limitations = ref<string[]>([])
const manageable = computed(() => organizations.value.some((item) => item.id === organizationID.value && (item.role === 'owner' || item.role === 'admin')))
const writing = computed(() => pending.value === 'import' || pending.value === 'manual')
let repoRequest = 0
let scope = 0
const successful = computed(() => outcomes.value.filter(item => item.status === 'imported'))
const failures = computed(() => outcomes.value.filter(item => item.status === 'error'))
function invalidate() {
  scope++
  repoRequest++
  selected.value = []
  pending.value = ''
  error.value = notice.value = ''
}
watch([organizationID, integrationID, manual], invalidate, { flush: 'sync' })
onUnmounted(invalidate)
watch(() => route.query.integration, id => {
  if (typeof id === 'string' && integrations.value.some(item => item.id === id)) integrationID.value = id
})
watch(() => route.query.organization, id => {
  if (typeof id === 'string' && organizations.value.some(item => item.id === id)) organizationID.value = id
})

onMounted(async () => {
  try {
    const [listed, found] = await Promise.all([listOrganizations(), listProjects()])
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    organizations.value = listed.body.items.filter((item) => item.role === 'owner' || item.role === 'admin')
    const requested = organizations.value.find(item => item.id === route.query.organization)
    organizationID.value = requested?.id ?? (organizations.value.length === 1 ? organizations.value[0].id : '')
    if (found.status === 200 && Array.isArray(found.body?.items)) projects.value = found.body.items
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
})

watch(organizationID, async (id, _, onCleanup) => {
  error.value = ''
  notice.value = ''
  limitations.value = []
  outcomes.value = []
  manualName.value = ''
  manualURL.value = ''
  integrations.value = []
  integrationID.value = ''
  projectID.value = ''
  discovering.value = !!id
  if (!id) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const result = await listIntegrations(id)
    if (!current) return
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      integrations.value = result.body.items.filter((item) => item.status === 'active')
      integrationID.value = integrations.value.find(item => item.id === route.query.integration)?.id ?? integrations.value[0]?.id ?? ''
    } else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current) error.value = errorText('network')
  } finally {
    if (current) discovering.value = false
  }
})

watch(integrationID, () => {
  outcomes.value = []
  query.value = orgFilter.value = ''
  page.value = 1
  void refresh()
})
watch(projectID, () => { selected.value = []; outcomes.value = []; notice.value = ''; limitations.value = [] })
watch(manual, () => { outcomes.value = []; notice.value = ''; error.value = ''; void refresh() })
watch(visibility, () => { page.value = 1; void refresh() })
watch(archived, () => { page.value = 1; void refresh() })

async function refresh() {
  const request = ++repoRequest
  repos.value = []
  selected.value = []
  total.value = 0
  if (!integrationID.value || manual.value) {
    if (pending.value === 'load') pending.value = ''
    return
  }
  pending.value = 'load'
  error.value = ''
  try {
    const result = await searchRepos(integrationID.value, { q: query.value, page: page.value, org: orgFilter.value, visibility: visibility.value, archived: archived.value })
    if (request !== repoRequest) return
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    repos.value = result.body.items
    pageSize.value = result.body.per_page
    total.value = result.body.total
  } catch {
    if (request === repoRequest) error.value = errorText('network')
  } finally {
    if (request === repoRequest) pending.value = ''
  }
}

function toggle(id: string) {
  if (selected.value.includes(id)) selected.value = selected.value.filter(item => item !== id)
  else selected.value = projectID.value ? [id] : [...selected.value, id]
}

async function importSelected() {
  if (!integrationID.value || !selected.value.length || pending.value || (projectID.value && selected.value.length > 1)) return
  const target = projects.value.find(p => p.id === projectID.value)?.name || t('git.createProject')
  const connection = integrations.value.find(item => item.id === integrationID.value)
  if (!connection) return
  const source = [connection.name, connection.provider, connection.base_url].join(' · ')
  const names = selected.value.map(id => repos.value.find(repo => repo.external_id === id)?.full_name || id)
  if (!window.confirm([source, ...names, t('ux.confirmImport', { n: names.length, target })].join('\n'))) return
  const current = scope
  pending.value = 'import'
  error.value = ''
  notice.value = ''
  try {
    const items = selected.value.map((externalID) => projectID.value
      ? { external_id: externalID, project_id: projectID.value }
      : { external_id: externalID, create_project: true })
    const result = await importRepositories(csrf.value, integrationID.value, items)
    if (current !== scope) return
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    const retained = outcomes.value.filter(item => !selected.value.includes(item.external_id))
    outcomes.value = retained.concat(result.body.items.map(item => ({
      ...item,
      name: repos.value.find(repo => repo.external_id === item.external_id)?.full_name || item.external_id,
    })))
    const failed = result.body.items.filter((item) => item.status !== 'imported')
    notice.value = failed.length || failures.value.length ? t('git.importPartial') : t('git.importDone')
    workspace.bumpProjects()
    await refresh()
  } catch {
    if (current === scope) error.value = errorText('network')
  } finally {
    if (current === scope) pending.value = ''
  }
}

async function connect() {
  if (!organizationID.value || !projectID.value || pending.value) return
  const current = scope
  pending.value = 'manual'
  error.value = ''
  limitations.value = []
  try {
    const result = await connectManual(csrf.value, organizationID.value, { project_id: projectID.value, clone_url: manualURL.value, name: manualName.value })
    if (current !== scope) return
    if (result.status !== 201 || !Array.isArray(result.body?.limitations)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    limitations.value = result.body.limitations
    notice.value = t('git.manualDone')
  } catch {
    if (current === scope) error.value = errorText('network')
  } finally {
    if (current === scope) pending.value = ''
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="!loaded || pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('git.importTitle') }}</h1>
          <p class="summary">
            {{ t('git.importSummary') }}
          </p>
        </div>
        <RouterLink
          class="btn"
          data-variant="secondary"
          to="/projects"
        >{{ t('nav.projects') }}</RouterLink>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="notice"
        :class="failures.length ? 'alert' : 'state-ok'"
        role="status"
      >
        {{ notice }}
      </p>
      <p v-if="!loaded">
        {{ t('git.loading') }}
      </p>
      <p
        v-else-if="!organizations.length"
        class="summary"
      >
        {{ t('git.forbidden') }}
      </p>
      <template v-else>
        <div class="ux-tools">
          <AppButton
            v-for="mode in [false,true]"
            :key="String(mode)"
            :disabled="writing"
            :pressed="manual === mode"
            :variant="manual === mode ? 'primary' : 'secondary'"
            @click="manual = mode"
          >
            {{ t(mode ? 'git.manualTitle' : 'ux.discovery') }}
          </AppButton>
        </div>
        <div class="import-scope">
          <article class="card">
            <h2>{{ t('git.title') }}</h2>
            <label
              class="field"
              for="import-org"
            ><span>{{ t('git.organization') }}</span>
              <AppSelect
                id="import-org"
                v-model="organizationID"
                :label="t('git.organization')"
                :disabled="writing"
                :options="[
                  { value: '', label: t('ux.choose') },
                  ...organizations.map(organization => ({ value: organization.id, label: organization.name })),
                ]"
              />
            </label>
            <label
              v-if="!manual && integrations.length"
              class="field"
              for="import-integration"
            ><span>{{ t('git.connection') }}</span>
              <AppSelect
                id="import-integration"
                v-model="integrationID"
                :label="t('git.connection')"
                :disabled="writing"
                :options="integrations.map(integration => ({ value: integration.id, label: `${integration.name} · ${integration.provider}` }))"
              />
            </label>
            <p
              v-if="!manual && discovering"
              role="status"
            >
              {{ t('git.loading') }}
            </p>
            <p
              v-else-if="!manual && manageable && !integrations.length && !error"
              class="summary"
            >
              {{ t('ux.noConnections') }}
              <RouterLink :to="{name:'integration-new',query:{organization:organizationID}}">{{ t('git.title') }}</RouterLink>
            </p>
            <label
              v-if="manageable && (manual || integrations.length)"
              class="field"
              for="import-project"
            ><span>{{ t('git.project') }}</span>
              <AppSelect
                id="import-project"
                v-model="projectID"
                :label="t('git.project')"
                :disabled="writing"
                :options="[
                  { value: '', label: t(manual ? 'git.project' : 'git.createProject') },
                  ...projects.filter(item => item.organization_id === organizationID).map(project => ({ value: project.id, label: project.name })),
                ]"
              />
            </label>
          </article>
          <section v-if="outcomes.length" class="card import-results" aria-live="polite">
            <div v-if="successful.length">
              <h3 class="state-ok">{{ t('git.importSuccess') }}</h3>
              <ul>
                <li v-for="item in successful" :key="item.external_id">
                  {{ item.name }}
                  <span v-if="item.hook_status === 'setup_required'"> · {{ t('git.hookRequired') }}</span>
                </li>
              </ul>
            </div>
            <div v-if="failures.length">
              <h3>{{ t('git.importFailed') }}</h3>
              <ul>
                <li v-for="item in failures" :key="item.external_id">
                  <label>
                    <input
                      type="checkbox"
                      :checked="selected.includes(item.external_id)"
                      :disabled="!!pending"
                      @change="toggle(item.external_id)"
                    >
                    {{ item.name }} · {{ t('git.importReasons.' + (item.code || 'unavailable')) }}
                  </label>
                </li>
              </ul>
              <AppButton
                :disabled="!!pending || !selected.length || selected.some(id => !failures.some(item => item.external_id === id))"
                @click="importSelected"
              >
                {{ t('git.retrySelected') }}
              </AppButton>
            </div>
          </section>
          <article
            v-if="!manual && integrationID"
            class="card"
          >
            <h2>{{ t('git.filters') }}</h2>
            <label
              class="field"
              for="import-q"
            ><span>{{ t('git.search') }}</span><input
              id="import-q"
              v-model="query"
              :disabled="writing"
              type="search"
              @change="page = 1; refresh()"
            ></label>
            <label
              class="field"
              for="import-owner"
            ><span>{{ t('git.owner') }}</span><input
              id="import-owner"
              v-model="orgFilter"
              :disabled="writing"
              @change="page = 1; refresh()"
            ></label>
            <label
              class="field"
              for="import-visibility"
            ><span>{{ t('git.visibility') }}</span>
              <AppSelect
                id="import-visibility"
                v-model="visibility"
                :label="t('git.visibility')"
                :disabled="writing"
                :options="[
                  { value: '', label: t('git.any') },
                  { value: 'public', label: t('git.public') },
                  { value: 'private', label: t('git.private') },
                ]"
              />
            </label>
            <label
              class="field"
              for="import-archived"
            ><span>{{ t('git.archived') }}</span>
              <AppSelect
                id="import-archived"
                v-model="archived"
                :label="t('git.archived')"
                :disabled="writing"
                :options="[
                  { value: '', label: t('git.any') },
                  { value: 'false', label: t('git.hideArchived') },
                  { value: 'true', label: t('git.onlyArchived') },
                ]"
              />
            </label>
            <AppButton
              variant="secondary"
              :pending="pending === 'load'"
              :disabled="!integrationID || writing"
              @click="refresh"
            >
              {{ t('git.refresh') }}
            </AppButton>
          </article>
        </div>
        <template v-if="!manual && manageable">
          <p
            v-if="integrationID && !repos.length && pending === '' && !error"
            class="summary"
          >
            {{ t('git.noMatchingRepos') }}
          </p>
          <div
            v-if="repos.length"
            class="pipeline-panel table-wrap"
          >
            <table>
              <thead>
                <tr>
                  <th />
                  <th>{{ t('git.name') }}</th>
                  <th>{{ t('git.visibility') }}</th>
                  <th>{{ t('git.status') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="repo in repos"
                  :key="repo.external_id"
                >
                  <td>
                    <input
                      type="checkbox"
                      :checked="selected.includes(repo.external_id)"
                      :disabled="pending !== '' || repo.imported"
                      :aria-label="repo.full_name || repo.name"
                      @change="toggle(repo.external_id)"
                    >
                  </td>
                  <td>{{ repo.full_name || `${repo.owner}/${repo.name}` }}</td>
                  <td>{{ repo.private ? t('git.private') : t('git.public') }}</td>
                  <td>
                    <span
                      v-if="repo.imported"
                      class="badge"
                      data-tone="success"
                    >{{ t('git.alreadyImported') }}</span>
                    <span
                      v-if="repo.archived"
                      class="badge"
                      data-tone="canceled"
                    >{{ t('git.archived') }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div
            v-if="integrationID"
            class="panel-actions"
          >
            <AppButton
              variant="secondary"
              :disabled="pending !== '' || page < 2"
              @click="page -= 1; refresh()"
            >
              {{ t('git.previous') }}
            </AppButton>
            <span>{{ page }} / {{ Math.max(page, Math.ceil(total / pageSize)) }}</span>
            <AppButton
              variant="secondary"
              :disabled="pending !== '' || page * pageSize >= total"
              @click="page += 1; refresh()"
            >
              {{ t('git.next') }}
            </AppButton>
            <span role="status">{{ t('ux.selection',{n:selected.length}) }}</span>
            <AppButton
              variant="secondary"
              :disabled="!!pending || !selected.length"
              @click="selected = []"
            >
              {{ t('ux.reset') }}
            </AppButton>
            <AppButton
              :pending="pending === 'import'"
              :disabled="pending !== '' || !selected.length"
              @click="importSelected"
            >
              {{ t('git.import') }}
            </AppButton>
          </div>
        </template>
        <form
          v-else-if="manual && manageable"
          class="card manual-form"
          @submit.prevent="connect"
        >
          <h2>{{ t('git.manualTitle') }}</h2>
          <p class="summary">
            {{ t('git.manualSummary') }}
          </p>
          <label
            class="field"
            for="manual-name"
          ><span>{{ t('git.name') }}</span><input
            id="manual-name"
            v-model="manualName"
            :disabled="writing"
            required
            maxlength="64"
            pattern="[A-Za-z0-9][A-Za-z0-9._\-]*"
            :title="t('git.nameFormat')"
          ></label>
          <label
            class="field"
            for="manual-url"
          ><span>{{ t('git.cloneURL') }}</span><input
            id="manual-url"
            v-model="manualURL"
            :disabled="writing"
            required
            placeholder="https://git.example/org/repo.git"
          ></label>
          <AppButton
            type="submit"
            variant="secondary"
            :pending="pending === 'manual'"
            :disabled="pending !== '' || !projectID || !manualURL.trim()"
          >
            {{ t('git.connect') }}
          </AppButton>
          <ul v-if="limitations.length">
            <li
              v-for="item in limitations"
              :key="item"
            >
              {{ t(`git.limits.${item}`) }}
            </li>
          </ul>
        </form>
      </template>
    </section>
  </AuthGate>
</template>

<style scoped>
.import-scope { display: grid; gap: 16px; }
.import-scope article { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,13rem),1fr)); align-items: end; gap: 12px; }
.import-scope h2 { grid-column: 1/-1; margin: 0; }
.import-scope .field { min-width: 0; margin: 0; }
.manual-form { max-width: 48rem; }
.import-results { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr)); gap: 16px; }
.import-results > div { min-width: 0; overflow-wrap: anywhere; }
.import-results h3 { margin: 0 0 8px; font-weight: 600; }
.import-results ul { display: grid; gap: 6px; list-style: none; margin: 0; padding: 0; }
.import-results label { display: flex; align-items: baseline; gap: 8px; cursor: pointer; }
.import-results button { margin-top: 12px; }
</style>
