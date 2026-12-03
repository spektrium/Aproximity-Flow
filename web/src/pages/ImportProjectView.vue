<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, listProjects, type Organization, type Project } from '../api/identity'
import { connectManual, importRepositories, listIntegrations, searchRepos, type GitIntegration, type GitRepo } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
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

onMounted(async () => {
  const listed = await listOrganizations()
  loaded.value = true
  if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
    error.value = errorText(apiCode(listed.body) || 'unknown')
    return
  }
  organizations.value = listed.body.items.filter((item) => item.role === 'owner' || item.role === 'admin')
  organizationID.value = organizations.value[0]?.id ?? ''
  const found = await listProjects()
  if (found.status === 200 && Array.isArray(found.body?.items)) projects.value = found.body.items
})

watch(organizationID, async (id) => {
  integrations.value = []
  integrationID.value = ''
  if (!id) return
  const result = await listIntegrations(id)
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    integrations.value = result.body.items.filter((item) => item.status === 'active')
    const requested = typeof route.query.integration === 'string' ? route.query.integration : ''
    integrationID.value = integrations.value.find((item) => item.id === requested)?.id ?? integrations.value[0]?.id ?? ''
  }
})

watch(integrationID, () => { void refresh() })

async function refresh() {
  repos.value = []
  selected.value = []
  if (!integrationID.value) return
  pending.value = 'load'
  error.value = ''
  try {
    const result = await searchRepos(integrationID.value, { q: query.value, page: page.value, org: orgFilter.value, visibility: visibility.value, archived: archived.value })
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    repos.value = result.body.items
    total.value = result.body.total
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function toggle(id: string) {
  selected.value = selected.value.includes(id) ? selected.value.filter((item) => item !== id) : [...selected.value, id]
}

async function importSelected() {
  if (!integrationID.value || !selected.value.length || pending.value) return
  pending.value = 'import'
  error.value = ''
  notice.value = ''
  try {
    const items = selected.value.map((externalID) => projectID.value
      ? { external_id: externalID, project_id: projectID.value }
      : { external_id: externalID, create_project: true })
    const result = await importRepositories(csrf.value, integrationID.value, items)
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    const failed = result.body.items.filter((item) => item.status !== 'imported')
    notice.value = failed.length ? t('git.importPartial') : t('git.importDone')
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function connect() {
  if (!organizationID.value || !projectID.value || pending.value) return
  pending.value = 'manual'
  error.value = ''
  limitations.value = []
  try {
    const result = await connectManual(csrf.value, organizationID.value, { project_id: projectID.value, clone_url: manualURL.value, name: manualName.value })
    if (result.status !== 201 || !Array.isArray(result.body?.limitations)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    limitations.value = result.body.limitations
    notice.value = t('git.manualDone')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== ''">
      <header class="page-head">
        <div>
          <h1>{{ t('git.importTitle') }}</h1>
          <p class="summary">
            {{ t('git.importSummary') }}
          </p>
        </div>
        <RouterLink
          class="btn"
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
        class="alert"
        role="status"
      >
        {{ notice }}
      </p>
      <p v-if="!loaded">
        {{ t('git.loading') }}
      </p>
      <p
        v-else-if="!manageable"
        class="summary"
      >
        {{ t('git.forbidden') }}
      </p>
      <template v-else>
        <div class="cards">
          <article class="card">
            <h2>{{ t('git.title') }}</h2>
            <label
              class="field"
              for="import-org"
            ><span>{{ t('git.organization') }}</span>
              <select
                id="import-org"
                v-model="organizationID"
              >
                <option
                  v-for="organization in organizations"
                  :key="organization.id"
                  :value="organization.id"
                >{{ organization.name }}</option>
              </select>
            </label>
            <label
              class="field"
              for="import-integration"
            ><span>{{ t('git.connection') }}</span>
              <select
                id="import-integration"
                v-model="integrationID"
              >
                <option
                  v-for="integration in integrations"
                  :key="integration.id"
                  :value="integration.id"
                >{{ integration.name }} · {{ integration.provider }}</option>
              </select>
            </label>
            <label
              class="field"
              for="import-project"
            ><span>{{ t('git.project') }}</span>
              <select
                id="import-project"
                v-model="projectID"
              >
                <option value="">{{ t('git.createProject') }}</option>
                <option
                  v-for="project in projects.filter((item) => item.organization_id === organizationID)"
                  :key="project.id"
                  :value="project.id"
                >{{ project.name }}</option>
              </select>
            </label>
          </article>
          <article class="card">
            <h2>{{ t('git.filters') }}</h2>
            <label
              class="field"
              for="import-q"
            ><span>{{ t('git.search') }}</span><input
              id="import-q"
              v-model="query"
              type="search"
              @change="page = 1; refresh()"
            ></label>
            <label
              class="field"
              for="import-owner"
            ><span>{{ t('git.owner') }}</span><input
              id="import-owner"
              v-model="orgFilter"
              @change="page = 1; refresh()"
            ></label>
            <label
              class="field"
              for="import-visibility"
            ><span>{{ t('git.visibility') }}</span>
              <select
                id="import-visibility"
                v-model="visibility"
                @change="page = 1; refresh()"
              >
                <option value="">{{ t('git.any') }}</option>
                <option value="public">{{ t('git.public') }}</option>
                <option value="private">{{ t('git.private') }}</option>
              </select>
            </label>
            <label
              class="field"
              for="import-archived"
            ><span>{{ t('git.archived') }}</span>
              <select
                id="import-archived"
                v-model="archived"
                @change="page = 1; refresh()"
              >
                <option value="">{{ t('git.any') }}</option>
                <option value="false">{{ t('git.hideArchived') }}</option>
                <option value="true">{{ t('git.onlyArchived') }}</option>
              </select>
            </label>
            <AppButton
              variant="secondary"
              :pending="pending === 'load'"
              @click="refresh"
            >
              {{ t('git.refresh') }}
            </AppButton>
          </article>
        </div>
        <p
          v-if="integrationID && !repos.length && pending === ''"
          class="summary"
        >
          {{ t('git.noRepos') }}
        </p>
        <div
          v-if="repos.length"
          class="table-wrap"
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
        <div class="wizard-footer">
          <AppButton
            variant="secondary"
            :disabled="page < 2"
            @click="page -= 1; refresh()"
          >
            {{ t('git.previous') }}
          </AppButton>
          <span>{{ page }} / {{ Math.max(1, Math.ceil(total / 50)) }}</span>
          <AppButton
            variant="secondary"
            :disabled="page * 50 >= total"
            @click="page += 1; refresh()"
          >
            {{ t('git.next') }}
          </AppButton>
          <AppButton
            :pending="pending === 'import'"
            :disabled="!selected.length"
            @click="importSelected"
          >
            {{ t('git.import') }}
          </AppButton>
        </div>
        <article class="card">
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
            maxlength="64"
          ></label>
          <label
            class="field"
            for="manual-url"
          ><span>{{ t('git.cloneURL') }}</span><input
            id="manual-url"
            v-model="manualURL"
            placeholder="https://git.example/org/repo.git"
          ></label>
          <AppButton
            variant="secondary"
            :pending="pending === 'manual'"
            :disabled="!projectID"
            @click="connect"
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
        </article>
      </template>
    </section>
  </AuthGate>
</template>
