<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import {
  apiCode,
  changePassword,
  fieldNames,
  listSessions,
  revokeSession,
  updateProfile,
  type SessionInfo,
} from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { user, csrf } = storeToRefs(session)
const router = useRouter()
const displayName = ref('')
const currentPassword = ref('')
const newPassword = ref('')
const sessions = ref<SessionInfo[]>([])
const pending = ref('')
const error = ref('')
const fields = ref<Record<string, string>>({})
const confirmID = ref('')

onMounted(() => {
  displayName.value = user.value?.display_name ?? ''
  void refresh()
})

async function refresh() {
  error.value = ''
  try {
    const result = await listSessions()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      sessions.value = result.body.items
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

async function saveName() {
  if (pending.value) return
  pending.value = 'name'
  fields.value = {}
  try {
    const result = await updateProfile(csrf.value, displayName.value)
    if (result.status === 200 && result.body?.user) {
      session.adopt(result.body.user)
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    for (const name of fieldNames(result.body)) fields.value[name] = fieldText(name)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function savePassword() {
  if (pending.value) return
  pending.value = 'password'
  fields.value = {}
  try {
    const result = await changePassword(csrf.value, currentPassword.value, newPassword.value)
    if (result.status === 200 && result.body?.user) {
      session.adopt(result.body.user)
      currentPassword.value = ''
      newPassword.value = ''
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    for (const name of fieldNames(result.body)) fields.value[name] = fieldText(name)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function confirmRevoke() {
  if (pending.value || !confirmID.value) return
  pending.value = 'revoke'
  try {
    const id = confirmID.value
    const current = sessions.value.some((item) => item.id === id && item.current)
    const result = await revokeSession(csrf.value, id)
    if (result.status === 204) {
      confirmID.value = ''
      if (current) {
        session.user = null
        await router.push('/login')
        return
      }
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function when(value: string) {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' }).format(new Date(value))
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== ''">
      <header class="page-head">
        <div>
          <h1>{{ t('identity.profileTitle') }}</h1>
          <p class="summary">
            {{ t('identity.profileSummary') }}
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
      <div class="split">
        <form
          class="panel"
          @submit.prevent="saveName"
        >
          <h2>{{ t('identity.profileSection') }}</h2>
          <FormField
            :label="t('identity.displayName')"
            name="display_name"
            :error="fields.display_name"
          >
            <input
              id="display_name"
              v-model="displayName"
              name="display_name"
              required
            >
          </FormField>
          <AppButton
            type="submit"
            :pending="pending === 'name'"
          >
            {{ t('identity.save') }}
          </AppButton>
        </form>
        <form
          class="panel"
          @submit.prevent="savePassword"
        >
          <h2>{{ t('identity.security') }}</h2>
          <FormField
            :label="t('identity.currentPassword')"
            name="current_password"
            :error="fields.current_password"
          >
            <input
              id="current_password"
              v-model="currentPassword"
              name="current_password"
              type="password"
              autocomplete="current-password"
              required
            >
          </FormField>
          <FormField
            :label="t('identity.newPassword')"
            name="new_password"
            :error="fields.new_password || fields.password"
          >
            <input
              id="new_password"
              v-model="newPassword"
              name="new_password"
              type="password"
              autocomplete="new-password"
              required
            >
          </FormField>
          <AppButton
            type="submit"
            :pending="pending === 'password'"
          >
            {{ t('identity.changePassword') }}
          </AppButton>
        </form>
      </div>
      <section class="panel">
        <h2>{{ t('identity.sessions') }}</h2>
        <p
          v-if="sessions.length === 0"
          class="summary"
        >
          {{ t('identity.noSessions') }}
        </p>
        <ul class="plain-list">
          <li
            v-for="item in sessions"
            :key="item.id"
          >
            <span>{{ when(item.created_at) }} – {{ when(item.expires_at) }}</span>
            <span v-if="item.current">{{ t('identity.currentSession') }}</span>
            <AppButton
              variant="danger"
              @click="confirmID = item.id"
            >
              {{ t('identity.revoke') }}
            </AppButton>
          </li>
        </ul>
        <p class="caption">
          {{ t('identity.preferencesHint') }}
        </p>
      </section>
      <AppModal
        :open="confirmID !== ''"
        :title="t('identity.revokeTitle')"
        :description="t('identity.revokeBody')"
        @update:open="confirmID = $event ? confirmID : ''"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmID = ''"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending === 'revoke'"
            @click="confirmRevoke"
          >
            {{ t('identity.revoke') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
