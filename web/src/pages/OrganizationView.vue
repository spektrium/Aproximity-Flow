<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import AuthGate from '../components/AuthGate.vue'
import DataTable from '../components/DataTable.vue'
import FormField from '../components/FormField.vue'
import {
  addMember,
  apiCode,
  canManage,
  createProject,
  fieldNames,
  getOrganization,
  listProjects,
  removeMember,
  setMemberRole,
  type Member,
  type Organization,
  type Project,
} from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const route = useRoute()
const organization = ref<Organization | null>(null)
const members = ref<Member[]>([])
const projects = ref<Project[]>([])
const username = ref('')
const role = ref('member')
const projectName = ref('')
const pending = ref('')
const error = ref('')
const missing = ref(false)
const loading = ref(true)
const fields = ref<Record<string, string>>({})
const removeID = ref('')
const manage = computed(() => canManage(organization.value?.role ?? ''))

let generation = 0
async function refresh() {
  const current = ++generation
  const id = String(route.params.id)
  organization.value = null
  members.value = []
  projects.value = []
  error.value = ''
  missing.value = false
  loading.value = true
  try {
    const [org, listed] = await Promise.all([getOrganization(id), listProjects()])
    if (current !== generation) return
    if (org.status === 404) {
      missing.value = true
      return
    }
    if (org.status !== 200 || !org.body?.organization) {
      error.value = errorText(apiCode(org.body) || 'unknown')
      return
    }
    organization.value = org.body.organization
    members.value = org.body.members ?? []
    projects.value = listed.status === 200 ? (listed.body?.items ?? []).filter((item) => item.organization_id === id) : []
    if (route.hash === '#project-name' && manage.value) {
      await nextTick()
      document.getElementById('project-name')?.focus()
    }
  } catch {
    if (current === generation) error.value = errorText('network')
  } finally {
    if (current === generation) loading.value = false
  }
}

onMounted(() => {
  void refresh()
})
watch(() => route.params.id, () => {
  void refresh()
})

async function invite() {
  if (pending.value || !organization.value) return
  pending.value = 'invite'
  fields.value = {}
  try {
    const result = await addMember(session.csrf, organization.value.id, username.value, role.value)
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

function onRole(member: Member, event: Event) {
  const target = event.target
  if (!(target instanceof HTMLSelectElement)) return
  void changeRole(member, target.value)
}

async function changeRole(member: Member, next: string) {
  if (pending.value || !organization.value) return
  pending.value = member.user_id
  try {
    const result = await setMemberRole(session.csrf, organization.value.id, member.user_id, next)
    if (result.status === 204) {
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

async function confirmRemove() {
  if (pending.value || !organization.value) return
  pending.value = 'remove'
  try {
    const result = await removeMember(session.csrf, organization.value.id, removeID.value)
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

async function addProject() {
  if (pending.value || !organization.value) return
  pending.value = 'project'
  fields.value = {}
  try {
    const result = await createProject(session.csrf, organization.value.id, projectName.value)
    if (result.status === 201) {
      projectName.value = ''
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
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== '' || loading">
      <header class="page-head">
        <div>
          <h1>{{ organization?.name || t('identity.orgsTitle') }}</h1>
          <p
            v-if="organization"
            class="summary"
          >
            {{ organization.slug }} · {{ t(`identity.roles.${organization.role}`) }}
          </p>
        </div>
      </header>
      <SkeletonBlock v-if="loading && !organization" />
      <p
        v-else-if="missing"
        class="summary"
      >
        {{ t('identity.notFound') }}
      </p>
      <p
        v-else-if="error && !organization"
        class="alert"
        role="alert"
      >
        {{ error }}
        <button
          type="button"
          class="btn"
          data-variant="secondary"
          @click="refresh"
        >
          {{ t('status.refresh') }}
        </button>
      </p>
      <template v-else-if="organization">
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <section class="panel">
          <h2>{{ t('identity.members') }}</h2>
          <form
            v-if="manage"
            class="form-row"
            @submit.prevent="invite"
          >
            <FormField
              :label="t('identity.username')"
              name="member-username"
              :error="fields.username"
            >
              <input
                id="member-username"
                v-model="username"
                required
              >
            </FormField>
            <FormField
              :label="t('identity.role')"
              name="member-role"
            >
              <select
                id="member-role"
                v-model="role"
              >
                <option value="member">
                  {{ t('identity.roles.member') }}
                </option>
                <option
                  v-if="organization.role === 'owner'"
                  value="admin"
                >
                  {{ t('identity.roles.admin') }}
                </option>
                <option
                  v-if="organization.role === 'owner'"
                  value="owner"
                >
                  {{ t('identity.roles.owner') }}
                </option>
              </select>
            </FormField>
            <AppButton
              type="submit"
              :pending="pending === 'invite'"
            >
              {{ t('identity.addMember') }}
            </AppButton>
          </form>
          <ul class="plain-list">
            <li
              v-for="member in members"
              :key="member.user_id"
            >
              <span>{{ member.display_name }} · {{ member.username }}</span>
              <select
                v-if="manage"
                :value="member.role"
                :aria-label="t('identity.role')"
                :disabled="pending === member.user_id"
                @change="onRole(member, $event)"
              >
                <option value="member">
                  {{ t('identity.roles.member') }}
                </option>
                <option value="admin">
                  {{ t('identity.roles.admin') }}
                </option>
                <option value="owner">
                  {{ t('identity.roles.owner') }}
                </option>
              </select>
              <span v-else>{{ t(`identity.roles.${member.role}`) }}</span>
              <AppButton
                v-if="manage"
                variant="danger"
                @click="removeID = member.user_id"
              >
                {{ t('identity.remove') }}
              </AppButton>
            </li>
          </ul>
        </section>
        <section class="panel">
          <h2>{{ t('identity.projects') }}</h2>
          <form
            v-if="manage"
            class="form-row"
            @submit.prevent="addProject"
          >
            <FormField
              :label="t('identity.projectName')"
              name="project-name"
              :error="fields.name"
            >
              <input
                id="project-name"
                v-model="projectName"
                required
              >
            </FormField>
            <AppButton
              type="submit"
              :pending="pending === 'project'"
            >
              {{ t('identity.createProject') }}
            </AppButton>
          </form>
          <p
            v-if="projects.length === 0"
            class="summary"
          >
            {{ t('identity.noProjects') }}
          </p>
          <DataTable
            v-else
            link-key="name"
            :columns="[
              { key: 'name', label: t('identity.projectName') },
              { key: 'role', label: t('identity.role') },
            ]"
            :rows="projects.map((item) => ({
              id: item.id,
              href: `/projects/${item.id}`,
              cells: { name: item.name, role: t(`identity.roles.${item.role}`) },
            }))"
          />
        </section>
      </template>
      <AppModal
        :open="removeID !== ''"
        :title="t('identity.removeTitle')"
        :description="t('identity.removeBody')"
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
            :pending="pending === 'remove'"
            @click="confirmRemove"
          >
            {{ t('identity.remove') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
