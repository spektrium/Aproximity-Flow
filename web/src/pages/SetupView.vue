<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import FormField from '../components/FormField.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { apiCode, bootstrap, fieldNames } from '../api/identity'
import { authError, useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { bootstrapRequired, bootstrapConfigured, csrf, ready } = storeToRefs(session)
const router = useRouter()
const route = useRoute()
const confirmation = ref('')
const token = ref('')
const username = ref('')
const email = ref('')
const displayName = ref('')
const password = ref('')
const pending = ref(false)
const error = ref('')
const fields = ref<Record<string, string>>({})

async function submit() {
  if (pending.value || !bootstrapRequired.value) return
  if (confirmation.value !== password.value) {
    error.value = 'mismatch'
    return
  }
  pending.value = true
  error.value = ''
  fields.value = {}
  try {
    const result = await bootstrap(csrf.value, {
      token: token.value,
      username: username.value,
      email: email.value,
      display_name: displayName.value,
      password: password.value,
    })
    if (result.status === 201 && result.body?.user) {
      // Bootstrap issues a session. Revoke it before asking for a fresh sign-in.
      bootstrapRequired.value = false
      token.value = password.value = confirmation.value = ''
      const ended = await session.logout()
      if (ended.status !== 204 && ended.status !== 401) {
        error.value = 'service'
        return
      }
      await router.replace({ name: 'login', query: route.query })
      return
    }
    const code = apiCode(result.body)
    error.value = ['invalid_bootstrap', 'bootstrap_closed', 'invalid', 'conflict'].includes(code) ? code : authError(result)
    if (code === 'bootstrap_closed') bootstrapRequired.value = false
    for (const name of fieldNames(result.body)) fields.value[name] = fieldText(name)
  } catch (reason) {
    error.value = authError(reason)
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section
    class="auth-setup"
    :aria-busy="pending"
  >
    <h1>{{ t('identity.setupTitle') }}</h1>
    <p
      v-if="error"
      role="alert"
    >
      {{ errorText(error) }}
    </p>
    <SkeletonBlock v-if="!ready" />
    <p
      v-else-if="!bootstrapRequired"
      role="status"
    >
      {{ t('identity.setupDone') }}
      <RouterLink to="/login">{{ t('identity.signIn') }}</RouterLink>
    </p>
    <p
      v-else-if="!bootstrapConfigured"
      role="status"
    >
      {{ t('identity.setupMissing') }}
    </p>
    <form
      v-else
      @submit.prevent="submit"
    >
      <FormField
        :label="t('identity.bootstrapToken')"
        name="token"
        :error="fields.token"
      >
        <input
          id="token"
          v-model="token"
          name="token"
          type="password"
          autocomplete="off"
          required
        >
      </FormField>
      <FormField
        :label="t('identity.username')"
        name="username"
        :error="fields.username"
      >
        <input
          id="username"
          v-model="username"
          name="username"
          autocomplete="username"
          required
        >
      </FormField>
      <FormField
        :label="t('identity.email')"
        name="email"
        :error="fields.email"
      >
        <input
          id="email"
          v-model="email"
          name="email"
          type="email"
          autocomplete="email"
          required
        >
      </FormField>
      <FormField
        :label="t('identity.displayName')"
        name="display_name"
        :error="fields.display_name"
      >
        <input
          id="display_name"
          v-model="displayName"
          name="display_name"
          autocomplete="name"
          required
        >
      </FormField>
      <FormField
        :label="t('identity.password')"
        name="password"
        :error="fields.password"
      >
        <input
          id="password"
          v-model="password"
          name="password"
          type="password"
          autocomplete="new-password"
          required
        >
      </FormField>
      <FormField
        :label="t('identity.confirmPassword')"
        name="confirmation"
      >
        <input
          id="confirmation"
          v-model="confirmation"
          type="password"
          name="confirmation"
          autocomplete="new-password"
          required
        >
      </FormField>
      <p class="caption">
        {{ t('identity.fields.password') }}
      </p>
      <AppButton
        type="submit"
        :pending="pending"
      >
        {{ pending ? t('identity.working') : t('identity.createAdmin') }}
      </AppButton>
    </form>
  </section>
</template>
