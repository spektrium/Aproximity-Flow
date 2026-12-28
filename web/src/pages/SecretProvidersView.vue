<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { listSecretProviders, setSecretProviderEnabled, testSecretProvider, type SecretProvider } from '../api/secretProviders'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useSystemStore } from '../stores/system'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const system = useSystemStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const organizationID = ref('')
watch(organizationID, () => { error.value = ''; void refresh() })
const items = ref<SecretProvider[]>([])
const pending = ref('')
const error = ref('')
const loaded = ref(false)
const loading = ref(false)
let request = 0
const enabled = computed(() => system.features.find((feature) => feature.id === 'secret.providers')?.enabled === true)
const manageable = () => {
  const organization = organizations.value.find((item) => item.id === organizationID.value)
  return organization?.role === 'owner' || organization?.role === 'admin'
}

onMounted(() => {
  void system.load()
  void load()
})

async function load() {
  error.value = ''
  try {
    const listed = await listOrganizations()
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    organizations.value = listed.body.items.filter(item => item.role === 'owner' || item.role === 'admin')
    if (!organizationID.value && organizations.value.length === 1) organizationID.value = organizations.value[0].id
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
}

async function refresh() {
  const current = ++request
  const id = organizationID.value
  items.value = []
  loading.value = Boolean(id)
  if (!id) return
  try {
    const result = await listSecretProviders(id)
    if (current !== request) return
    if (result.status === 200 && Array.isArray(result.body?.items)) items.value = result.body.items
    else error.value ||= errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current === request) error.value ||= errorText('network')
  } finally {
    if (current === request) loading.value = false
  }
}

function stamp(value?: string) {
  if (!value) return t('providers.neverTested')
  return new Date(value).toLocaleString(locale.value)
}

async function act(id: string, action: 'test' | 'disable' | 'enable') {
  if (pending.value) return
  error.value = ''
  pending.value = id + action
  try {
    const result = action === 'test'
      ? await testSecretProvider(csrf.value, id)
      : await setSecretProviderEnabled(csrf.value, id, action === 'enable')
    if (result.status !== 200) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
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
      :aria-busy="!loaded || loading || pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('providers.title') }}</h1>
          <p class="summary">
            {{ t('providers.summary') }}
          </p>
        </div>
        <RouterLink
          v-if="enabled && manageable()"
          class="btn"
          data-variant="primary"
          to="/secret-providers/new"
        >
          {{ t('providers.add') }}
        </RouterLink>
      </header>
      <p
        v-if="!enabled && system.features.length"
        class="summary"
      >
        {{ t('unavailable.capability') }}
      </p>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-else-if="!loaded || loading"
        role="status"
      >
        {{ t('providers.loading') }}
      </p>
      <p
        v-else-if="loaded && !organizations.length"
        class="summary"
      >
        {{ t('providers.forbidden') }}
      </p>
      <label
        v-if="enabled && organizations.length > 1"
        class="field admin-filter"
        for="provider-org"
      >
        <span>{{ t('git.organization') }}</span>
        <AppSelect
          id="provider-org"
          v-model="organizationID"
          :label="t('git.organization')"
          :disabled="pending !== ''"
          :options="[
            { value: '', label: t('ux05.chooseOrganization') },
            ...organizations.map(organization => ({ value: organization.id, label: organization.name })),
          ]"
        />
      </label>
      <p
        v-if="enabled && loaded && organizations.length > 1 && !organizationID"
        class="summary"
      >
        {{ t('ux05.chooseOrgToContinue') }}
      </p>
      <p
        v-if="enabled && loaded && !loading && organizationID && !items.length && !error"
        class="summary"
      >
        {{ t('providers.empty') }}
      </p>
      <div
        v-if="enabled && items.length"
        class="table-wrap panel provider-table"
      >
        <table>
          <thead>
            <tr>
              <th>{{ t('providers.name') }}</th>
              <th>{{ t('providers.type') }}</th>
              <th>{{ t('providers.state') }}</th>
              <th>{{ t('providers.lastTest') }}</th>
              <th>{{ t('providers.linked') }}</th>
              <th>{{ t('providers.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="item.id"
            >
              <td>
                <RouterLink :to="`/secret-providers/${item.id}`">
                  {{ item.name }}
                </RouterLink>
              </td>
              <td>{{ item.provider_type }}</td>
              <td>{{ t(item.enabled ? 'providers.enabled' : 'providers.disabled') }}</td>
              <td>
                {{ item.last_test_result ? t(`providers.result.${item.last_test_result === 'ok' ? 'ok' : 'failed'}`) : t('providers.neverTested') }}
                <span class="caption">{{ stamp(item.last_test_at) }}</span>
              </td>
              <td>{{ item.linked_projects }}</td>
              <td class="provider-actions">
                <AppButton
                  variant="secondary"
                  :disabled="pending !== ''"
                  @click="act(item.id, 'test')"
                >
                  {{ t('providers.test') }}
                </AppButton>
                <AppButton
                  variant="secondary"
                  :disabled="pending !== ''"
                  @click="act(item.id, item.enabled ? 'disable' : 'enable')"
                >
                  {{ t(item.enabled ? 'providers.disable' : 'providers.enable') }}
                </AppButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </AuthGate>
</template>

<style scoped>
.provider-table :is(th, td) { white-space: normal; }
.provider-actions { display: flex; flex-wrap: wrap; gap: 8px; }
@media (max-width: 700px) {
  .provider-table,
  .provider-table table,
  .provider-table tbody,
  .provider-table tr,
  .provider-table td { display: block; width: 100%; }
  .provider-table thead { display: none; }
  .provider-table tr { padding: 8px 0; border-bottom: 1px solid var(--af-border); }
  .provider-table td { height: auto; border-bottom: 0; }
  .provider-table td:nth-child(2),
  .provider-table td:nth-child(4),
  .provider-table td:nth-child(5) { display: none; }
  .provider-actions { display: flex; flex-direction: column; align-items: stretch; }
  .provider-actions .btn { width: 100%; }
}
</style>
