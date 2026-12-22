<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode } from '../api/identity'
import { getNetworkPolicy, setNetworkPolicy, type NetworkPolicy } from '../api/secretProviders'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const policy = ref<NetworkPolicy>({ allow_private: false, allow_http: false, allow_loopback: false, allowed_hosts: [] })
const hosts = ref('')
const error = ref('')
const pending = ref(false)
const loaded = ref(false)

onMounted(async () => {
  try {
    const result = await getNetworkPolicy()
    if (result.status === 200) {
      policy.value = result.body
      hosts.value = (result.body.allowed_hosts || []).join('\n')
    } else error.value = result.status === 403 ? t('providers.forbidden') : errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
})

async function save() {
  if (pending.value) return
  pending.value = true
  error.value = ''
  try {
    const result = await setNetworkPolicy(csrf.value, {
      ...policy.value,
      allowed_hosts: hosts.value.split('\n').map(item => item.trim()).filter(Boolean),
    })
    if (result.status === 200) {
      policy.value = result.body
      hosts.value = (result.body.allowed_hosts || []).join('\n')
    } else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="!loaded || pending"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('providers.networkTitle') }}</h1>
          <p class="summary">
            {{ t('providers.networkSummary') }}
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
        v-else-if="loaded"
        class="panel provider-policy"
        @submit.prevent="save"
      >
        <label class="variable-policy-option">
          <input
            v-model="policy.allow_private"
            type="checkbox"
          >
          {{ t('providers.allowPrivate') }}
        </label>
        <label class="variable-policy-option">
          <input
            v-model="policy.allow_http"
            type="checkbox"
          >
          {{ t('providers.allowHTTP') }}
        </label>
        <label class="variable-policy-option">
          <input
            v-model="policy.allow_loopback"
            type="checkbox"
          >
          {{ t('providers.allowLoopback') }}
        </label>
        <label
          class="field"
          for="provider-hosts"
        >
          <span>{{ t('providers.allowedHosts') }}</span>
          <textarea
            id="provider-hosts"
            v-model="hosts"
            rows="4"
          />
        </label>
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

<style scoped>
.provider-policy {
  display: grid;
  gap: 12px;
  padding: 16px;
}
.provider-policy .variable-policy-option {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  line-height: 1.4;
}
.provider-policy .variable-policy-option input {
  margin-top: 3px;
  flex: none;
}
</style>
