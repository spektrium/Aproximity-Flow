<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AppSelect from '../components/AppSelect.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import {
  apiCode,
  createUser,
  fieldNames,
  listUsers,
  revokeUserSessions,
  setUserStatus,
  type User,
} from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { csrf, user } = storeToRefs(session)
const users = ref<User[]>([])
const pending = ref('')
const error = ref('')
const fields = ref<Record<string, string>>({})
const creating = ref(false)
const username = ref('')
const email = ref('')
const displayName = ref('')
const role = ref('member')
const temporary = ref('')
const confirm = ref<{ id: string; kind: 'disable' | 'enable' | 'revoke' } | null>(null)

onMounted(() => {
  void refresh()
})

async function refresh() {
  error.value = ''
  try {
    const result = await listUsers()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      users.value = result.body.items
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

async function submitCreate() {
  if (pending.value) return
  pending.value = 'create'
  fields.value = {}
  try {
    const result = await createUser(csrf.value, {
      username: username.value,
      email: email.value,
      display_name: displayName.value,
      platform_role: role.value,
    })
    if (result.status === 201 && result.body?.temporary_password) {
      temporary.value = result.body.temporary_password
      creating.value = false
      username.value = ''
      email.value = ''
      displayName.value = ''
      role.value = 'member'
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

async function applyConfirm() {
  if (!confirm.value || pending.value) return
  pending.value = confirm.value.kind
  const target = confirm.value
  try {
    const result = target.kind === 'revoke'
      ? await revokeUserSessions(csrf.value, target.id)
      : await setUserStatus(csrf.value, target.id, target.kind === 'disable')
    if (result.status === 204) {
      confirm.value = null
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    confirm.value = null
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function when(value?: string) {
  if (!value) return t('identity.never')
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' }).format(new Date(value))
}
</script>

<template>
  <AuthGate admin>
    <section :aria-busy="pending !== ''">
      <header class="page-head">
        <div>
          <h1>{{ t('identity.usersTitle') }}</h1>
          <p class="summary">
            {{ t('identity.usersSummary') }}
          </p>
        </div>
        <AppButton @click="error = ''; creating = true">
          {{ t('identity.createUser') }}
        </AppButton>
      </header>
      <p
        v-if="error && !creating"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="users.length === 0 && !error"
        class="summary"
      >
        {{ t('identity.noUsers') }}
      </p>
      <div
        v-else
        class="table-wrap panel"
      >
        <table>
          <thead>
            <tr>
              <th scope="col">
                {{ t('identity.username') }}
              </th>
              <th scope="col">
                {{ t('identity.email') }}
              </th>
              <th scope="col">
                {{ t('identity.role') }}
              </th>
              <th scope="col">
                {{ t('identity.accountStatus') }}
              </th>
              <th scope="col">
                {{ t('identity.lastLogin') }}
              </th>
              <th scope="col">
                {{ t('identity.actions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in users"
              :key="item.id"
            >
              <td>{{ item.username }}</td>
              <td>{{ item.email }}</td>
              <td>{{ t(`identity.roles.${item.platform_role}`) }}</td>
              <td>{{ t(`identity.account.${item.status}`) }}</td>
              <td>{{ when(item.last_login_at) }}</td>
              <td class="row-actions">
                <AppButton
                  v-if="item.status === 'active'"
                  variant="danger"
                  :disabled="item.id === user?.id && users.filter((entry) => entry.platform_role === 'admin' && entry.status === 'active').length < 2"
                  @click="confirm = { id: item.id, kind: 'disable' }"
                >
                  {{ t('identity.deactivate') }}
                </AppButton>
                <AppButton
                  v-else
                  variant="secondary"
                  @click="confirm = { id: item.id, kind: 'enable' }"
                >
                  {{ t('identity.activate') }}
                </AppButton>
                <AppButton
                  variant="secondary"
                  @click="confirm = { id: item.id, kind: 'revoke' }"
                >
                  {{ t('identity.resetSessions') }}
                </AppButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <AppModal
        :open="creating"
        :title="t('identity.createUser')"
        :description="t('identity.createUserHelp')"
        @update:open="creating = $event"
      >
        <form @submit.prevent="submitCreate">
          <p
            v-if="error"
            class="alert"
            role="alert"
          >
            {{ error }}
          </p>
          <FormField
            :label="t('identity.username')"
            name="new-username"
            :error="fields.username"
          >
            <input
              id="new-username"
              v-model="username"
              required
            >
          </FormField>
          <FormField
            :label="t('identity.email')"
            name="new-email"
            :error="fields.email"
          >
            <input
              id="new-email"
              v-model="email"
              type="email"
              required
            >
          </FormField>
          <FormField
            :label="t('identity.displayName')"
            name="new-display"
            :error="fields.display_name"
          >
            <input
              id="new-display"
              v-model="displayName"
              required
            >
          </FormField>
          <FormField
            :label="t('identity.role')"
            name="new-role"
          >
            <AppSelect
              id="new-role"
              v-model="role"
              :label="t('identity.role')"
              :options="[
                { value: 'member', label: t('identity.roles.member') },
                { value: 'admin', label: t('identity.roles.admin') },
              ]"
            />
          </FormField>
          <div class="modal-actions">
            <AppButton
              variant="secondary"
              @click="creating = false"
            >
              {{ t('identity.cancel') }}
            </AppButton>
            <AppButton
              type="submit"
              :pending="pending === 'create'"
            >
              {{ t('identity.createUser') }}
            </AppButton>
          </div>
        </form>
      </AppModal>
      <AppModal
        :open="temporary !== ''"
        :title="t('identity.temporaryTitle')"
        :description="t('identity.temporaryBody')"
        @update:open="temporary = $event ? temporary : ''"
      >
        <p class="mono secret">
          {{ temporary }}
        </p>
        <div class="modal-actions">
          <AppButton @click="temporary = ''">
            {{ t('identity.close') }}
          </AppButton>
        </div>
      </AppModal>
      <AppModal
        :open="confirm !== null"
        :title="t('identity.confirmTitle')"
        :description="t('identity.confirmBody')"
        @update:open="confirm = $event ? confirm : null"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirm = null"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending === 'disable' || pending === 'enable' || pending === 'revoke'"
            @click="applyConfirm"
          >
            {{ t('identity.confirm') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
