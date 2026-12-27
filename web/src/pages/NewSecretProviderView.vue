<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { createSecretProvider, testSecretProvider, type SecretProviderConfig } from '../api/secretProviders'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const router = useRouter()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const organizationID = ref('')
const name = ref('')
const description = ref('')
const deployment = ref<SecretProviderConfig['deployment']>('cloud_us')
const baseURL = ref('https://app.infisical.com')
const clientID = ref('')
const clientSecret = ref('')
const organizationSlug = ref('')
const caPEM = ref('')
const pending = ref(false)
const error = ref('')
const createdID = ref('')

watch(deployment, (value) => {
  if (value === 'cloud_us') baseURL.value = 'https://app.infisical.com'
  if (value === 'cloud_eu') baseURL.value = 'https://eu.infisical.com'
  if (value === 'self_hosted' && (baseURL.value === 'https://app.infisical.com' || baseURL.value === 'https://eu.infisical.com')) baseURL.value = ''
})

onMounted(async () => {
  try {
    const listed = await listOrganizations()
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    organizations.value = listed.body.items.filter(item => item.role === 'owner' || item.role === 'admin')
    organizationID.value = organizations.value.length === 1 ? organizations.value[0].id : ''
  } catch {
    error.value = errorText('network')
  }
})

function config(): SecretProviderConfig {
  return {
    deployment: deployment.value,
    base_url: baseURL.value,
    auth_method: 'universal_auth',
    client_id: clientID.value,
    organization_slug: organizationSlug.value || undefined,
    ca_pem: caPEM.value || undefined,
  }
}

async function save() {
  if (pending.value || !organizationID.value) return
  pending.value = true
  error.value = ''
  try {
    const created = await createSecretProvider(csrf.value, organizationID.value, {
      name: name.value,
      description: description.value,
      provider_type: 'infisical',
      public_config: config(),
      client_secret: clientSecret.value,
    })
    clientSecret.value = ''
    if (created.status !== 201) {
      error.value = errorText(apiCode(created.body) || 'unknown')
      return
    }
    createdID.value = created.body.id
    const tested = await testSecretProvider(csrf.value, created.body.id)
    if (tested.status !== 200) error.value = errorText(apiCode(tested.body) || 'unknown')
    await router.push(`/secret-providers/${created.body.id}`)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AuthGate>
    <section class="admin-page">
      <header class="page-head">
        <div>
          <h1>{{ t('providers.add') }}</h1>
          <p class="summary">
            {{ t('providers.formSummary') }}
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
      <form
        class="panel"
        @submit.prevent="save"
      >
        <FormField
          :label="t('git.organization')"
          name="provider-create-org"
        >
          <select
            id="provider-create-org"
            v-model="organizationID"
            required
          >
            <option
              value=""
              disabled
            >
              {{ t('ux05.chooseOrganization') }}
            </option>
            <option
              v-for="organization in organizations"
              :key="organization.id"
              :value="organization.id"
            >
              {{ organization.name }}
            </option>
          </select>
        </FormField>
        <FormField
          :label="t('providers.name')"
          name="provider-create-name"
        >
          <input
            id="provider-create-name"
            v-model="name"
            required
            maxlength="80"
          >
        </FormField>
        <FormField
          :label="t('variables.description')"
          name="provider-create-description"
        >
          <input
            id="provider-create-description"
            v-model="description"
            maxlength="1024"
          >
        </FormField>
        <FormField
          :label="t('providers.deployment')"
          name="provider-create-deployment"
        >
          <select
            id="provider-create-deployment"
            v-model="deployment"
          >
            <option value="cloud_us">
              {{ t('providers.cloudUS') }}
            </option>
            <option value="cloud_eu">
              {{ t('providers.cloudEU') }}
            </option>
            <option value="self_hosted">
              {{ t('providers.selfHosted') }}
            </option>
          </select>
        </FormField>
        <FormField
          :label="t('providers.baseURL')"
          name="provider-create-url"
        >
          <input
            id="provider-create-url"
            v-model="baseURL"
            required
            :readonly="deployment !== 'self_hosted'"
          >
        </FormField>
        <FormField
          :label="t('providers.clientID')"
          name="provider-create-client"
        >
          <input
            id="provider-create-client"
            v-model="clientID"
            required
            autocomplete="off"
          >
        </FormField>
        <FormField
          :label="t('providers.clientSecret')"
          name="provider-create-secret"
        >
          <input
            id="provider-create-secret"
            v-model="clientSecret"
            type="password"
            required
            autocomplete="new-password"
          >
        </FormField>
        <FormField
          :label="t('providers.orgSlug')"
          name="provider-create-slug"
        >
          <input
            id="provider-create-slug"
            v-model="organizationSlug"
            autocomplete="off"
          >
        </FormField>
        <FormField
          :label="t('providers.ca')"
          name="provider-create-ca"
        >
          <textarea
            id="provider-create-ca"
            v-model="caPEM"
            rows="4"
          />
        </FormField>
        <AppButton
          type="submit"
          :disabled="pending"
        >
          {{ t('providers.save') }}
        </AppButton>
      </form>
    </section>
  </AuthGate>
</template>
