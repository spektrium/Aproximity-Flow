<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import ErrorState from '../components/ErrorState.vue'
import FormField from '../components/FormField.vue'
import {
  apiCode,
  fieldNames,
  getProject,
  grantProject,
  revokeProject,
  type Project,
  type ProjectMember,
} from '../api/identity'
import { getJSON } from '../api/client'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const route = useRoute()
const project = ref<Project | null>(null)
const members = ref<ProjectMember[]>([])
const username = ref('')
const role = ref('read')
const pending = ref('')
const error = ref('')
const missing = ref(false)
const fields = ref<Record<string, string>>({})
const removeID = ref('')
const manage = computed(() => project.value?.permissions?.includes('project.members.manage') === true)
const online = ref<boolean | null>(null)

async function refresh() {
  const id = String(route.params.id)
  error.value = ''
  missing.value = false
  try {
    const result = await getProject(id)
    if (id !== route.params.id) return
    if (result.status === 404) {
      missing.value = true
      return
    }
    if (result.status !== 200 || !result.body?.project) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    project.value = result.body.project
    members.value = result.body.members ?? []
    const summary = await getJSON<{online:boolean}>('/api/v1/projects/'+encodeURIComponent(id)+'/runner-availability').catch(() => null)
    if (id === route.params.id && summary?.status === 200 && typeof summary.body.online === 'boolean') online.value = summary.body.online
  } catch {
    if (id === route.params.id) error.value = errorText('network')
  }
}

watch(() => route.params.id, () => {
  online.value = null
  project.value = null
  members.value = []
  void refresh()
}, { immediate: true })

async function grant() {
  if (pending.value || !project.value) return
  pending.value = 'grant'
  fields.value = {}
  try {
    const result = await grantProject(session.csrf, project.value.id, username.value, role.value)
    if (result.status === 204) {
      username.value = ''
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
  if (pending.value || !project.value) return
  pending.value = 'revoke'
  try {
    const result = await revokeProject(session.csrf, project.value.id, removeID.value)
    if (result.status === 204) {
      removeID.value = ''
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    removeID.value = ''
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
      class="project-settings"
      :aria-busy="pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ project?.name || t('polish.projectSettings') }}</h1>
          <p
            v-if="project"
            class="summary"
          >
            {{ project.organization_name }} · {{ project.slug }}
          </p>
        </div>
      </header>
      <p
        v-if="missing"
        class="summary"
      >
        {{ t('identity.notFound') }}
      </p>
      <ErrorState
        v-else-if="!project && error"
        :message="error"
        @retry="refresh"
      />
      <SkeletonBlock v-else-if="!project" />
      <template v-else>
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <TabsRoot default-value="general">
          <TabsList
            class="tabs-list"
            :aria-label="t('identity.settings')"
          >
            <TabsTrigger
              value="general"
            >
              {{ t('identity.general') }}
            </TabsTrigger>
            <TabsTrigger
              value="permissions"
            >
              {{ t('identity.permissions') }}
            </TabsTrigger>
          </TabsList>
          <TabsContent
            class="panel"
            value="general"
          >
            <dl class="facts">
              <div>
                <dt>{{ t('identity.projectName') }}</dt>
                <dd>{{ project.name }}</dd>
              </div>
              <div>
                <dt>{{ t('identity.slug') }}</dt>
                <dd>{{ project.slug }}</dd>
              </div>
              <div>
                <dt>{{ t('identity.role') }}</dt>
                <dd>{{ t(`identity.roles.${project.role}`) }}</dd>
              </div>
            </dl>
            <p
              v-if="online !== null"
              data-testid="runner-availability"
            >
              {{ t(online ? 'access.runnerOnline' : 'access.runnerOffline') }}
            </p>
          </TabsContent>
          <TabsContent
            class="panel"
            value="permissions"
          >
            <p class="summary">
              {{ t('ux.direct') }}
              <RouterLink :to="{name:'project-access',params:{id:project.id}}">{{ t('access.effective') }}</RouterLink>
            </p>
            <form
              v-if="manage"
              class="form-row"
              @submit.prevent="grant"
            >
              <FormField
                :label="t('identity.username')"
                name="grant-username"
                :error="fields.username"
              >
                <input
                  id="grant-username"
                  v-model="username"
                  required
                >
              </FormField>
              <FormField
                :label="t('identity.role')"
                name="grant-role"
              >
                <select
                  id="grant-role"
                  v-model="role"
                >
                  <option value="read">
                    {{ t('identity.roles.read') }}
                  </option>
                  <option value="write">
                    {{ t('identity.roles.write') }}
                  </option>
                  <option value="admin">
                    {{ t('identity.roles.admin') }}
                  </option>
                </select>
              </FormField>
              <AppButton
                type="submit"
                :pending="pending === 'grant'"
              >
                {{ t('identity.grant') }}
              </AppButton>
            </form>
            <p
              v-if="members.length === 0"
              class="summary"
            >
              {{ t('identity.noGrants') }}
            </p>
            <ul class="plain-list">
              <li
                v-for="member in members"
                :key="member.user_id"
              >
                <span>{{ member.username }} · {{ t(`identity.roles.${member.role}`) }}</span>
                <AppButton
                  v-if="manage"
                  variant="danger"
                  :disabled="!!pending"
                  @click="removeID = member.user_id"
                >
                  {{ t('identity.revoke') }}
                </AppButton>
              </li>
            </ul>
          </TabsContent>
        </TabsRoot>
      </template>
      <AppModal
        :open="removeID !== ''"
        :title="t('identity.revokeTitle')"
        :description="[members.find(item => item.user_id === removeID)?.username, t('identity.revokeGrantBody'),t('ux.direct')].join(' · ')"
        @update:open="removeID = $event ? removeID : ''"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="removeID = ''"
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
