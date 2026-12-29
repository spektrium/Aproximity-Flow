<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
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
import { useWorkspaceStore } from '../stores/workspace'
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

const workspace = useWorkspaceStore()
const sectionErrors = ref<string[]>([])
const notice = ref('')
let generation = 0

function failure(result: { status: number; body: unknown }) {
  const code = apiCode(result.body)
  const known = ['authentication_failed', 'permission_denied', 'network_policy_denied', 'tls_verification_failed', 'provider_in_use', 'invalid_mapping', 'request_timeout', 'provider_disabled']
  if (known.includes(code)) return t('providers.failures.' + code)
  const codes: Record<number, string> = { 400: 'invalid', 401: 'unauthenticated', 403: 'forbidden', 404: 'not_found', 409: 'stale', 412: 'stale', 422: 'invalid', 429: 'rate_limited' }
  return errorText(codes[result.status] || 'service')
}

async function load(current: number, keepInput = false) {
  const target = id.value
  sectionErrors.value = []
  loaded.value = false
  try {
    const provider = await getSecretProvider(target)
    if (current !== generation) return
    if (provider.status !== 200 || provider.body?.id !== target) {
      item.value = undefined
      sectionErrors.value.push(failure(provider))
      return
    }
    item.value = provider.body
    if (!keepInput) {
      name.value = provider.body.name
      description.value = provider.body.description
    }
    const [mapped, listed, catalog] = await Promise.allSettled([
      listProviderMappings(target), listProjects(), listExternalProjects(target),
    ])
    if (current !== generation) return
    function items<T>(result: PromiseSettledResult<{ status: number; body: { items: T[] } }>, label: string): T[] {
      if (result.status === 'fulfilled' && result.value.status === 200 && Array.isArray(result.value.body?.items)) return result.value.body.items
      const reason = result.status === 'fulfilled' ? failure(result.value) : errorText('network')
      sectionErrors.value.push(t(label) + ' — ' + reason)
      return []
    }
    mappings.value = items(mapped, 'providers.mapping')
    projects.value = items(listed, 'nav.projects').filter(project => project.organization_id === provider.body.organization_id)
    externalProjects.value = items(catalog, 'providers.externalProject')
    if (!projects.value.some(project => project.id === projectID.value)) projectID.value = ''
    if (!externalProjects.value.some(project => project.id === externalProjectID.value)) {
      externalProjectID.value = externalProjects.value.length === 1 ? externalProjects.value[0].id : ''
    }
  } catch {
    if (current !== generation) return
    item.value = undefined
    sectionErrors.value.push(errorText('network'))
  } finally {
    if (current === generation) loaded.value = true
  }
}

watch([id, () => session.user?.id, () => workspace.selected], () => {
  generation++
  item.value = undefined
  mappings.value = []
  projects.value = []
  externalProjects.value = []
  projectID.value = externalProjectID.value = environments.value = prefixes.value = ''
  rotateSecret.value = name.value = description.value = ''
  error.value = notice.value = pending.value = ''
  sectionErrors.value = []
  if (session.user && id.value) void load(generation)
}, { immediate: true, flush: 'sync' })
onUnmounted(() => { generation++ })

function projectName(id: string) {
  return projects.value.find(project => project.id === id)?.name || id
}

function externalName(id: string) {
  return externalProjects.value.find(project => project.id === id)?.name || id
}

function testLabel(result?: string) {
  if (result === 'ok' || result === 'failed') return t(`providers.result.${result}`)
  return t('providers.neverTested')
}

function stamp(value?: string) {
  return value ? new Date(value).toLocaleString(locale.value) : t('providers.neverTested')
}

async function run(action: string, fn: () => Promise<{ status: number; body: unknown }>) {
  if (pending.value) return
  const current = generation
  pending.value = action
  error.value = notice.value = ''
  try {
    const result = await fn()
    if (current !== generation) return
    if (result.status < 200 || result.status >= 300) error.value = failure(result)
    else if (action === 'delete' && result.status === 204) {
      await router.push('/secret-providers')
      return
    } else notice.value = t('providers.done')
    await load(current, action !== 'save' || !!error.value)
  } catch {
    if (current !== generation) return
    error.value = t('providers.uncertain')
    await load(current, true)
  } finally {
    if (current === generation) pending.value = ''
  }
}

async function save() {
  await run('save', () => updateSecretProvider(csrf.value, id.value, { name: name.value, description: description.value }))
}

async function rotate() {
  const current = generation
  const target = id.value
  await run('rotate', async () => {
    const request = rotateSecretProvider(csrf.value, target, { client_secret: rotateSecret.value })
    rotateSecret.value = ''
    const staged = await request
    if (current !== generation || staged.status !== 200) return staged
    const tested = await testSecretProvider(csrf.value, target, true)
    if (current !== generation || tested.status !== 200) return tested
    return activateSecretProviderRotation(csrf.value, target)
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
  await run('delete', () => deleteSecretProvider(csrf.value, id.value))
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
      <p v-if="notice" role="status">{{ notice }}</p>
      <p v-for="message in sectionErrors" :key="message" class="alert" role="alert">{{ message }}</p>
      <AppButton v-if="sectionErrors.length" variant="secondary" :disabled="!!pending || !loaded" @click="load(generation, true)">
        {{ t('providers.refresh') }}
      </AppButton>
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
            <AppSelect
              id="provider-map-project"
              v-model="projectID"
              :label="t('nav.projects')"
              :options="[
                { value: '', label: '—' },
                ...projects.map(project => ({ value: project.id, label: project.name })),
              ]"
            />
          </FormField>
          <FormField
            :label="t('providers.externalProject')"
            name="provider-map-external"
          >
            <AppSelect
              v-if="externalProjects.length"
              id="provider-map-external"
              v-model="externalProjectID"
              :label="t('providers.externalProject')"
              :options="externalProjects.map(project => ({ value: project.id, label: project.name }))"
            />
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
            :disabled="!!pending || !loaded || !projectID || !externalProjectID"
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
