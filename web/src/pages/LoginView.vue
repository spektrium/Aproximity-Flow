<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import FormField from '../components/FormField.vue'
import { apiCode, fieldNames, login } from '../api/identity'
import { safeNext, useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { bootstrapRequired, csrf, ready } = storeToRefs(session)
const router = useRouter()
const route = useRoute()
const username = ref('')
const password = ref('')
const remember = ref(false)
const pending = ref(false)
const error = ref('')
const fields = ref<Record<string, string>>({})

async function submit() {
  if (pending.value || !ready.value || !csrf.value) return
  pending.value = true
  error.value = ''
  fields.value = {}
  try {
    const result = await login(csrf.value, username.value, password.value, remember.value)
    if (result.status === 200 && result.body?.user) {
      session.adopt(result.body.user)
      await router.push(safeNext(route.query.next))
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    for (const name of fieldNames(result.body)) fields.value[name] = fieldText(name)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section
    class="auth-card panel"
    :aria-busy="pending"
  >
    <h1>{{ t('identity.loginTitle') }}</h1>
    <p class="summary">
      {{ t('identity.loginSummary') }}
    </p>
    <p
      v-if="error"
      class="alert"
      role="alert"
    >
      {{ error }}
    </p>
    <form @submit.prevent="submit">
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
          :aria-invalid="fields.username ? 'true' : undefined"
          :aria-describedby="fields.username ? 'username-error' : undefined"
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
          autocomplete="current-password"
          required
          :aria-invalid="fields.password ? 'true' : undefined"
          :aria-describedby="fields.password ? 'password-error' : undefined"
        >
      </FormField>
      <label class="check">
        <input
          v-model="remember"
          type="checkbox"
        >
        {{ t('identity.remember') }}
      </label>
      <AppButton
        type="submit"
        :pending="pending"
        :disabled="!ready || !csrf"
      >
        {{ pending ? t('identity.working') : t('identity.signIn') }}
      </AppButton>
    </form>
    <p class="caption">
      {{ t('identity.recoveryHint') }}
    </p>
    <p v-if="bootstrapRequired">
      <RouterLink to="/setup">
        {{ t('identity.setupLink') }}
      </RouterLink>
    </p>
  </section>
</template>
