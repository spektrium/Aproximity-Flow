<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, listProjects, type Organization, type Project } from '../api/identity'
import { createIntegration, importRepository, probeIntegration, type GitIntegration, type GitRepo } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const projects = ref<Project[]>([])
const organizationID = ref('')
const projectID = ref('')
const provider = ref('gitea')
const authType = ref('personal_access_token')
const name = ref('')
const baseURL = ref('')
const token = ref('')
const pending = ref('')
const error = ref('')
const capabilities = ref<string[]>([])
const repos = ref<GitRepo[]>([])
const created = ref<GitIntegration | null>(null)

onMounted(async () => {
  const listed = await listOrganizations()
  if (listed.status === 200 && Array.isArray(listed.body?.items)) {
    organizations.value = listed.body.items.filter((item) => item.role === 'owner' || item.role === 'admin')
    if (organizations.value[0]) organizationID.value = organizations.value[0].id
  }
  const found = await listProjects()
  if (found.status === 200 && Array.isArray(found.body?.items)) projects.value = found.body.items
})

async function probe() {
  if (pending.value) return
  pending.value = 'probe'
  error.value = ''
  try {
    const result = await probeIntegration(csrf.value, organizationID.value, { provider: provider.value, base_url: baseURL.value, token: token.value })
    if (result.status !== 200 || !Array.isArray(result.body?.capabilities)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    capabilities.value = result.body.capabilities
    repos.value = result.body.repos ?? []
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function save() {
  if (pending.value) return
  pending.value = 'save'
  error.value = ''
  try {
    const result = await createIntegration(csrf.value, organizationID.value, { provider: provider.value, auth_type: authType.value, name: name.value, base_url: baseURL.value, token: token.value })
    if (result.status !== 201 || !result.body?.id) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    created.value = result.body
    token.value = ''
    if (projects.value[0]) projectID.value = projects.value[0].id
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function attach(repo: GitRepo) {
  if (!created.value || pending.value) return
  pending.value = repo.external_id
  error.value = ''
  try {
    const result = await importRepository(csrf.value, created.value.id, { external_id: repo.external_id, project_id: projectID.value })
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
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
          <h1>{{ t('git.newTitle') }}</h1>
          <p class="summary">
            {{ t('git.newSummary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="!organizations.length"
        class="summary"
      >
        {{ t('git.forbidden') }}
      </p>
      <form
        v-else-if="!created"
        class="form"
        @submit.prevent="save"
      >
        <label
          class="field"
          for="git-new-org"
        >
          <span>{{ t('git.organization') }}</span>
          <select
            id="git-new-org"
            v-model="organizationID"
          >
            <option
              v-for="organization in organizations"
              :key="organization.id"
              :value="organization.id"
            >
              {{ organization.name }}
            </option>
          </select>
        </label>
        <label
          class="field"
          for="git-provider"
        >
          <span>{{ t('git.provider') }}</span>
          <select
            id="git-provider"
            v-model="provider"
          >
            <option value="gitea">
              Gitea
            </option>
            <option value="forgejo">
              Forgejo
            </option>
            <option value="github">
              GitHub
            </option>
          </select>
        </label>
        <label
          class="field"
          for="git-auth"
        >
          <span>{{ t('git.authType') }}</span>
          <select
            id="git-auth"
            v-model="authType"
          >
            <option value="personal_access_token">{{ t('git.personalToken') }}</option>
            <option value="service_account">{{ t('git.serviceAccount') }}</option>
          </select>
        </label>
        <label
          class="field"
          for="git-name"
        >
          <span>{{ t('git.name') }}</span>
          <input
            id="git-name"
            v-model="name"
            required
            maxlength="64"
          >
        </label>
        <label
          class="field"
          for="git-url"
        >
          <span>{{ t('git.url') }}</span>
          <input
            id="git-url"
            v-model="baseURL"
            required
            type="url"
          >
        </label>
        <label
          class="field"
          for="git-token"
        >
          <span>{{ t('git.token') }}</span>
          <input
            id="git-token"
            v-model="token"
            required
            type="password"
            autocomplete="off"
          >
        </label>
        <div class="row-actions">
          <AppButton
            type="button"
            variant="secondary"
            :pending="pending === 'probe'"
            :disabled="pending !== ''"
            @click="probe"
          >
            {{ t('git.test') }}
          </AppButton>
          <AppButton
            type="submit"
            :pending="pending === 'save'"
            :disabled="pending !== ''"
          >
            {{ t('git.save') }}
          </AppButton>
        </div>
        <p
          v-if="capabilities.length"
          class="caption"
        >
          {{ capabilities.join(', ') }}
        </p>
      </form>
      <div v-else>
        <p class="alert">
          {{ t('git.secretOnce') }}
        </p>
        <p class="mono">
          {{ created.webhook_url }}
        </p>
        <p class="mono">
          {{ created.webhook_secret }}
        </p>
        <label
          class="field"
          for="git-project"
        >
          <span>{{ t('git.project') }}</span>
          <select
            id="git-project"
            v-model="projectID"
          >
            <option
              v-for="project in projects"
              :key="project.id"
              :value="project.id"
            >
              {{ project.name }}
            </option>
          </select>
        </label>
        <ul>
          <li
            v-for="repo in repos"
            :key="repo.external_id"
          >
            {{ repo.owner }}/{{ repo.name }}
            <AppButton
              variant="secondary"
              :pending="pending === repo.external_id"
              :disabled="pending !== '' || !projectID"
              @click="attach(repo)"
            >
              {{ t('git.import') }}
            </AppButton>
          </li>
        </ul>
        <p v-if="!repos.length">
          {{ t('git.noRepos') }}
        </p>
        <RouterLink to="/admin/integrations">
          {{ t('git.back') }}
        </RouterLink>
      </div>
    </section>
  </AuthGate>
</template>
