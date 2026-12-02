<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import FormField from '../components/FormField.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { apiCode, bootstrap, fieldNames } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { bootstrapRequired, bootstrapConfigured, csrf, ready } = storeToRefs(session)
const router = useRouter()
const token = ref('')
const username = ref('')
const email = ref('')
const displayName = ref('')
const password = ref('')
const pending = ref(false)
const error = ref('')
const fields = ref<Record<string, string>>({})

async function submit() {
  if (pending.value) return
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
      session.adopt(result.body.user)
      await router.push('/')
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
    <h1>{{ t('identity.setupTitle') }}</h1>
    <p class="summary">
      {{ t('identity.setupSummary') }}
    </p>
    <SkeletonBlock v-if="!ready" />
    <p
      v-else-if="!bootstrapConfigured"
      class="alert"
      role="status"
    >
      {{ t('identity.setupMissing') }}
    </p>
    <p
      v-else-if="!bootstrapRequired"
      class="alert"
      role="status"
    >
      {{ t('identity.setupDone') }}
      <RouterLink to="/login">
        {{ t('identity.signIn') }}
      </RouterLink>
    </p>
    <form
      v-else
      @submit.prevent="submit"
    >
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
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
      <AppButton
        type="submit"
        :pending="pending"
      >
        {{ pending ? t('identity.working') : t('identity.createAdmin') }}
      </AppButton>
    </form>
  </section>
</template>
