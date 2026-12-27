<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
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
  listUsers,
  removeMember,
  setMemberRole,
  type Member,
  type Organization,
  type Project,
  type User,
} from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const workspace = useWorkspaceStore()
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
const hierarchyOn = computed(() => session.can('hierarchy.enabled'))
const directory = ref<User[]>([])
const memberFilter = ref('')
const inviteOpen = ref(false)
const inviteChoices = computed(() => {
  const taken = new Set(members.value.map(item => item.username))
  const needle = memberFilter.value.trim().toLowerCase()
  return directory.value.filter(item => !taken.has(item.username) && (!needle || item.username.includes(needle) || item.display_name.toLowerCase().includes(needle)))
})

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
    if (session.can('platform.admin.access')) {
      const users = await listUsers()
      if (current === generation && users.status === 200) directory.value = users.body.items ?? []
    } else directory.value = []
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
      inviteOpen.value = false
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
      workspace.bumpProjects()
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
    <section
      class="organization-page"
      :aria-busy="pending !== '' || loading"
    >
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
        <p class="summary">
          {{ t(hierarchyOn ? 'ops.hierarchyOn' : 'ops.hierarchyOff') }}
          <span v-if="!hierarchyOn">
            {{ t('ops.hierarchyDocs') }}:
            <a
              href="https://github.com/spektrium/Aproximity-Flow/blob/main/docs/administration/hierarchical-access.md"
              rel="noopener noreferrer"
            >AFLOW_HIERARCHY=on</a>
          </span>
        </p>
        <section class="panel">
          <h2>{{ t('ops.orgMembership') }}</h2>
          <p class="summary">
            {{ t('ops.inviteHint') }}
          </p>
          <p
            v-if="session.can('platform.admin.access')"
            class="summary"
          >
            <RouterLink to="/admin/users">{{ t('ops.createAccount') }}</RouterLink>
          </p>
          <AppButton
            v-if="manage"
            type="button"
            @click="inviteOpen = true"
          >
            {{ t('identity.addMember') }}
          </AppButton>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>{{ t('identity.displayName') }}</th>
                  <th>{{ t('identity.username') }}</th>
                  <th>{{ t('identity.role') }}</th>
                  <th>{{ t('ops.source') }}</th>
                  <th>{{ t('ops.orgScope') }}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="member in members"
                  :key="member.user_id"
                >
                  <td>{{ member.display_name }}</td>
                  <td>{{ member.username }}</td>
                  <td>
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
                  </td>
                  <td>{{ t('ops.orgAssignment') }}</td>
                  <td>{{ t('ops.orgScope') }}</td>
                  <td>
                    <AppButton
                      v-if="manage"
                      variant="danger"
                      @click="removeID = member.user_id"
                    >
                      {{ t('identity.remove') }}
                    </AppButton>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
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
      <AppDrawer
        :open="inviteOpen"
        :title="t('ops.inviteTitle')"
        :description="t('ops.inviteHint')"
        @update:open="inviteOpen = $event"
      >
        <form
          class="form-row"
          @submit.prevent="invite"
        >
          <FormField
            v-if="inviteChoices.length"
            :label="t('ops.searchMembers')"
            name="member-filter"
          >
            <input
              id="member-filter"
              v-model="memberFilter"
            >
          </FormField>
          <FormField
            :label="t('identity.username')"
            name="member-username"
            :error="fields.username"
          >
            <select
              v-if="inviteChoices.length"
              id="member-username"
              v-model="username"
              required
            >
              <option value="">
                {{ t('ops.pickMember') }}
              </option>
              <option
                v-for="user in inviteChoices"
                :key="user.id"
                :value="user.username"
              >
                {{ user.display_name }} · {{ user.username }}
              </option>
            </select>
            <input
              v-else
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
                v-if="organization?.role === 'owner'"
                value="admin"
              >
                {{ t('identity.roles.admin') }}
              </option>
              <option
                v-if="organization?.role === 'owner'"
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
      </AppDrawer>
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

<style scoped>
.organization-page .form-row .field { flex: 0 1 16rem; max-width: 20rem; }
.organization-page .panel { display: grid; gap: 12px; }
.organization-page .panel > .btn { justify-self: start; width: max-content; }
</style>
