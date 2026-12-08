<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import {
  apiCode,
  canManage,
  fieldNames,
  getProject,
  grantProject,
  revokeProject,
  type Project,
  type ProjectMember,
} from '../api/identity'
import VariableList from '../components/VariableList.vue'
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
const manage = computed(() => canManage(project.value?.role ?? ''))
const writeVariables = computed(() => manage.value || project.value?.role === 'write')
const later = ['git', 'runners', 'triggers', 'webhooks', 'retention']

async function refresh() {
  error.value = ''
  missing.value = false
  try {
    const result = await getProject(String(route.params.id))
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
  } catch {
    error.value = errorText('network')
  }
}

onMounted(() => {
  void refresh()
})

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
      <p
        v-if="missing"
        class="summary"
      >
        {{ t('identity.notFound') }}
      </p>
      <template v-else-if="project">
        <header class="page-head">
          <div>
            <h1>{{ project.name }}</h1>
            <p class="summary">
              {{ project.organization_name }} · {{ project.slug }}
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
            <TabsTrigger value="variables">
              {{ t('variables.title') }}
            </TabsTrigger>
            <TabsTrigger value="secrets">
              {{ t('variables.secrets') }}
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
            <ul class="plain-list">
              <li
                v-for="item in later"
                :key="item"
              >
                <span>{{ t(`identity.later.${item}`) }}</span>
                <span>{{ t('featureStatus.planned') }}</span>
              </li>
            </ul>
          </TabsContent>
          <TabsContent
            class="panel"
            value="permissions"
          >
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
                  @click="removeID = member.user_id"
                >
                  {{ t('identity.revoke') }}
                </AppButton>
              </li>
            </ul>
          </TabsContent>
          <TabsContent
            class="panel"
            value="variables"
          >
            <VariableList
              v-if="project"
              :project-id="project.id"
              :secret="false"
              :writable="writeVariables"
            />
          </TabsContent>
          <TabsContent
            class="panel"
            value="secrets"
          >
            <VariableList
              v-if="project"
              :project-id="project.id"
              :secret="true"
              :writable="writeVariables"
            />
          </TabsContent>
        </TabsRoot>
      </template>
      <AppModal
        :open="removeID !== ''"
        :title="t('identity.revokeTitle')"
        :description="t('identity.revokeGrantBody')"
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
