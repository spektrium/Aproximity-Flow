<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import { apiCode, listProjects, type Project } from '../api/identity'
import {
  activateSecretProviderRotation,
  deleteProviderMapping,
  deleteSecretProvider,
  getSecretProvider,
  listExternalProjects,
  listProviderMappings,
  putProviderMapping,
  rotateSecretProvider,
  setSecretProviderEnabled,
  testSecretProvider,
  updateSecretProvider,
  type SecretProvider,
  type SecretProviderMapping,
} from '../api/secretProviders'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const item = ref<SecretProvider>()
const mappings = ref<SecretProviderMapping[]>([])
const projects = ref<Project[]>([])
const externalProjects = ref<{ id: string; name: string; slug: string }[]>([])
const error = ref('')
const pending = ref('')
const name = ref('')
const description = ref('')
const rotateSecret = ref('')
const projectID = ref('')
const externalProjectID = ref('')
const environments = ref('')
const prefixes = ref('')
const loaded = ref(false)

const id = computed(() => String(route.params.id || ''))

async function load() {
  error.value = ''
  try {
    const [provider, mapped, listed] = await Promise.all([
      getSecretProvider(id.value),
      listProviderMappings(id.value),
      listProjects(),
    ])
    if (provider.status !== 200) {
      error.value = provider.status === 404 ? t('identity.notFound') : errorText(apiCode(provider.body) || 'unknown')
      return
    }
    item.value = provider.body
    name.value = provider.body.name
    description.value = provider.body.description
    mappings.value = mapped.status === 200 && Array.isArray(mapped.body?.items) ? mapped.body.items : []
    projects.value = listed.status === 200 && Array.isArray(listed.body?.items)
      ? listed.body.items.filter(project => project.organization_id === provider.body.organization_id)
      : []
    if (projectID.value && !projects.value.some(project => project.id === projectID.value)) projectID.value = ''
    const catalog = await listExternalProjects(id.value)
    if (catalog.status === 200 && Array.isArray(catalog.body?.items)) externalProjects.value = catalog.body.items
    if (!externalProjectID.value && externalProjects.value.length === 1) externalProjectID.value = externalProjects.value[0].id
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
}

onMounted(() => { void load() })
watch(id, () => { loaded.value = false; void load() })

function projectName(id: string) {
  return projects.value.find(project => project.id === id)?.name || id
}

function externalName(id: string) {
  return externalProjects.value.find(project => project.id === id)?.name || id
}

function testLabel(result?: string) {
  if (result === 'ok' || result === 'failed') return t(`providers.result.${result}`)
  return result || t('providers.neverTested')
}

function stamp(value?: string) {
  return value ? new Date(value).toLocaleString(locale.value) : t('providers.neverTested')
}

async function run(action: string, fn: () => Promise<{ status: number; body: unknown }>) {
  if (pending.value) return
  pending.value = action
  error.value = ''
  try {
    const result = await fn()
    if (result.status >= 400) error.value = errorText(apiCode(result.body) || 'unknown')
    await load()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function save() {
  await run('save', () => updateSecretProvider(csrf.value, id.value, { name: name.value, description: description.value }))
}

async function rotate() {
  await run('rotate', async () => {
    const staged = await rotateSecretProvider(csrf.value, id.value, { client_secret: rotateSecret.value })
    rotateSecret.value = ''
    if (staged.status !== 200) return staged
    const tested = await testSecretProvider(csrf.value, id.value, true)
    if (tested.status !== 200) return tested
    return activateSecretProviderRotation(csrf.value, id.value)
  })
}

async function assign() {
  await run('map', () => putProviderMapping(csrf.value, id.value, {
    project_id: projectID.value,
    external_project_id: externalProjectID.value,
    allowed_environments: environments.value.split(',').map(item => item.trim()).filter(Boolean),
    allowed_path_prefixes: prefixes.value.split('\n').map(item => item.trim()).filter(Boolean),
  }))
}

async function remove() {
  await run('delete', async () => {
    const result = await deleteSecretProvider(csrf.value, id.value)
    if (result.status === 204) await router.push('/secret-providers')
    return result
  })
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
          <h1>{{ item?.name || t('providers.title') }}</h1>
          <p class="summary">
            {{ t('providers.detailSummary') }}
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
        v-else-if="!loaded"
        role="status"
      >
        {{ t('providers.loading') }}
      </p>
      <template v-if="item">
        <p class="summary">
          {{ t(item.enabled ? 'providers.enabled' : 'providers.disabled') }}
          · {{ t('providers.lastTest') }}: {{ testLabel(item.last_test_result) }}
          · {{ stamp(item.last_test_at) }}
        </p>
        <p
          v-if="item.has_credentials"
          class="summary"
        >
          {{ t('providers.credentialsSaved') }}
        </p>
        <p
          v-if="item.pending_rotation"
          class="summary"
        >
          {{ t('providers.pendingRotation') }}
        </p>
        <form
          class="panel"
          @submit.prevent="save"
        >
          <FormField
            :label="t('providers.name')"
            name="provider-edit-name"
          >
            <input
              id="provider-edit-name"
              v-model="name"
              required
            >
          </FormField>
          <FormField
            :label="t('variables.description')"
            name="provider-edit-description"
          >
            <input
              id="provider-edit-description"
              v-model="description"
            >
          </FormField>
          <AppButton
            type="submit"
            :disabled="pending !== ''"
          >
            {{ t('providers.save') }}
          </AppButton>
        </form>
        <div class="panel">
          <AppButton
            variant="secondary"
            :disabled="pending !== ''"
            @click="run('test', () => testSecretProvider(csrf, item!.id))"
          >
            {{ t('providers.test') }}
          </AppButton>
          <AppButton
            variant="secondary"
            :disabled="pending !== ''"
            @click="run('toggle', () => setSecretProviderEnabled(csrf, item!.id, !item!.enabled))"
          >
            {{ t(item.enabled ? 'providers.disable' : 'providers.enable') }}
          </AppButton>
          <AppButton
            variant="secondary"
            :disabled="pending !== ''"
            @click="remove"
          >
            {{ t('providers.remove') }}
          </AppButton>
        </div>
        <form
          class="panel"
          @submit.prevent="rotate"
        >
          <h2>{{ t('providers.rotate') }}</h2>
          <p class="summary">
            {{ t('providers.rotateHint') }}
          </p>
          <FormField
            :label="t('providers.clientSecret')"
            name="provider-rotate-secret"
          >
            <input
              id="provider-rotate-secret"
              v-model="rotateSecret"
              type="password"
              autocomplete="new-password"
              required
            >
          </FormField>
          <AppButton
            type="submit"
            :disabled="pending !== ''"
          >
            {{ t('providers.rotate') }}
          </AppButton>
        </form>
        <form
          class="panel"
          @submit.prevent="assign"
        >
          <h2>{{ t('providers.mapping') }}</h2>
          <FormField
            :label="t('nav.projects')"
            name="provider-map-project"
          >
            <select
              id="provider-map-project"
              v-model="projectID"
              required
            >
              <option value="">
                —
              </option>
              <option
                v-for="project in projects"
                :key="project.id"
                :value="project.id"
              >
                {{ project.name }}
              </option>
            </select>
          </FormField>
          <FormField
            :label="t('providers.externalProject')"
            name="provider-map-external"
          >
            <select
              v-if="externalProjects.length"
              id="provider-map-external"
              v-model="externalProjectID"
              required
            >
              <option
                v-for="project in externalProjects"
                :key="project.id"
                :value="project.id"
              >
                {{ project.name }}
              </option>
            </select>
            <input
              v-else
              id="provider-map-external"
              v-model="externalProjectID"
              required
            >
          </FormField>
          <FormField
            :label="t('providers.environments')"
            name="provider-map-env"
          >
            <input
              id="provider-map-env"
              v-model="environments"
              required
            >
          </FormField>
          <FormField
            :label="t('providers.prefixes')"
            name="provider-map-paths"
          >
            <textarea
              id="provider-map-paths"
              v-model="prefixes"
              rows="3"
              required
            />
          </FormField>
          <AppButton
            type="submit"
            :disabled="pending !== ''"
          >
            {{ t('providers.assign') }}
          </AppButton>
        </form>
        <div
          v-if="mappings.length"
          class="table-wrap panel provider-table"
        >
          <table>
            <thead>
              <tr>
                <th>{{ t('nav.projects') }}</th>
                <th>{{ t('providers.externalProject') }}</th>
                <th>{{ t('providers.environments') }}</th>
                <th>{{ t('providers.prefixes') }}</th>
                <th>{{ t('providers.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="mapping in mappings"
                :key="mapping.id"
              >
                <td>{{ projectName(mapping.project_id) }}</td>
                <td>{{ externalName(mapping.external_project_id) }}</td>
                <td>{{ mapping.allowed_environments.join(', ') }}</td>
                <td>{{ mapping.allowed_path_prefixes.join(', ') }}</td>
                <td>
                  <AppButton
                    variant="secondary"
                    :disabled="pending !== ''"
                    @click="run('unmap', () => deleteProviderMapping(csrf, mapping.id))"
                  >
                    {{ t('providers.remove') }}
                  </AppButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </section>
  </AuthGate>
</template>

<style scoped>
.provider-table :is(th, td) { white-space: normal; overflow-wrap: anywhere; }
</style>
