<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Eye, EyeOff } from '@lucide/vue'
import AppButton from '../components/AppButton.vue'
import FormField from '../components/FormField.vue'
import { isUser, login } from '../api/identity'
import { authError } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const session = useSessionStore()
const username = ref('')
const password = ref('')
const visible = ref(false)
const remember = ref(false)
const pending = ref(false)
const error = ref('')

async function submit() {
  if (pending.value || !session.csrf) return
  pending.value = true
  error.value = ''
  session.expired = false
  visible.value = false
  try {
    const result = await login(session.csrf, username.value, password.value, remember.value)
    if (result.status === 200 && isUser(result.body?.user)) {
      session.adopt(result.body.user)
      return
    }
    error.value = authError(result)
  } catch (reason) {
    error.value = authError(reason)
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section :aria-busy="pending">
    <h1>{{ t('identity.loginTitle') }}</h1>
    <p
      v-if="session.expired"
      role="status"
    >
      {{ t('identity.expired') }}
    </p>
    <form @submit.prevent="submit">
      <FormField
        :label="t('identity.username')"
        name="username"
      >
        <input
          id="username"
          v-model="username"
          name="username"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          :readonly="pending"
          required
        >
      </FormField>
      <div class="auth-password">
        <FormField
          :label="t('identity.password')"
          name="password"
        >
          <input
            id="password"
            v-model="password"
            name="password"
            :type="visible ? 'text' : 'password'"
            autocomplete="current-password"
            :readonly="pending"
            required
          >
        </FormField>
        <button
          type="button"
          class="auth-eye"
          :aria-label="t(visible ? 'identity.hide' : 'identity.show')"
          :disabled="pending"
          @click="visible = !visible"
        >
          <component
            :is="visible ? EyeOff : Eye"
            :size="19"
            aria-hidden="true"
          />
        </button>
      </div>
      <label class="check">
        <input
          v-model="remember"
          type="checkbox"
          :disabled="pending"
        >
        {{ t('identity.remember') }}
      </label>
      <AppButton
        type="submit"
        :pending="pending"
        :disabled="!session.csrf"
      >
        {{ pending ? t('identity.working') : t('identity.signIn') }}
      </AppButton>
      <div class="auth-feedback">
        <p
          v-if="error"
          role="alert"
        >
          {{ t('identity.errors.' + error) }}
        </p>
      </div>
    </form>
    <RouterLink
      v-if="session.bootstrapRequired"
      :to="{ name: 'setup', query: $route.query }"
    >
      {{ t('identity.setupLink') }}
    </RouterLink>
  </section>
</template>
