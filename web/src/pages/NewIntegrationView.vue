<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, listProjects, type Organization, type Project } from '../api/identity'
import { createIntegration, importRepository, probeIntegration, type GitIntegration, type GitRepo } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const route = useRoute()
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
const notice = ref('')
const loaded = ref(false)
const capabilities = ref<string[]>([])
const repos = ref<GitRepo[]>([])
const created = ref<GitIntegration | null>(null)
const availableProjects = computed(() => projects.value.filter(item => item.organization_id === organizationID.value))

watch([provider, organizationID, baseURL, token], () => {
  if (created.value) return
  capabilities.value = []
  repos.value = []
})

onMounted(async () => {
  try {
    const [listed, found] = await Promise.all([listOrganizations(), listProjects()])
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    organizations.value = listed.body.items.filter(item => item.role === 'owner' || item.role === 'admin')
    const requested = organizations.value.find(item => item.id === route.query.organization)
    organizationID.value = requested?.id ?? (organizations.value.length === 1 ? organizations.value[0].id : '')
    if (found.status === 200 && Array.isArray(found.body?.items)) projects.value = found.body.items
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
})

async function probe() {
  if (pending.value || !organizationID.value) return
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
  if (pending.value || !organizationID.value) return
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
    projectID.value = ''
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function attach(repo: GitRepo) {
  if (!created.value || pending.value || !projectID.value) return
  pending.value = repo.external_id
  error.value = ''
  notice.value = ''
  try {
    const result = await importRepository(csrf.value, created.value.id, { external_id: repo.external_id, project_id: projectID.value })
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else notice.value = t('git.importDone')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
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
        v-else-if="!organizations.length && !error"
        class="summary"
      >
        {{ t('git.forbidden') }}
      </p>
      <form
        v-else-if="organizations.length && !created"
        class="admin-form card"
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
            :disabled="pending !== ''"
          >
            <option
              value=""
              disabled
            >{{ t('ux.choose') }}</option>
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
            :disabled="pending !== ''"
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
            :disabled="pending !== ''"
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
            :disabled="pending !== ''"
            required
            maxlength="64"
            pattern="[A-Za-z0-9][A-Za-z0-9._\-]*"
            placeholder="platform-git"
            :title="t('git.nameFormat')"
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
            :disabled="pending !== ''"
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
            :disabled="pending !== ''"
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
            :disabled="!!pending || !organizationID"
            @click="probe"
          >
            {{ t('git.test') }}
          </AppButton>
          <AppButton
            type="submit"
            :pending="pending === 'save'"
            :disabled="!!pending || !organizationID"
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
      <article
        v-else-if="created"
        class="admin-form card"
      >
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
          v-if="availableProjects.length && repos.length"
          class="field"
          for="git-project"
        >
          <span>{{ t('git.project') }}</span>
          <select
            id="git-project"
            v-model="projectID"
            :disabled="pending !== ''"
          >
            <option value="">
              —
            </option>
            <option
              v-for="project in availableProjects"
              :key="project.id"
              :value="project.id"
            >
              {{ project.name }}
            </option>
          </select>
        </label>
        <ul v-if="availableProjects.length && repos.length">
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
        <div class="panel-actions">
          <RouterLink
            to="/integrations"
            class="btn"
            data-variant="secondary"
          >{{ t('git.back') }}</RouterLink>
          <RouterLink
            class="btn"
            :to="{ name: 'project-import', query: { organization: created.organization_id, integration: created.id } }"
          >{{ t('git.importTitle') }}</RouterLink>
        </div>
      </article>
    </section>
  </AuthGate>
</template>
