<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import ErrorState from '../components/ErrorState.vue'
import FormField from '../components/FormField.vue'
import {
  apiCode,
  canManage,
  fieldNames,
  getOrganization,
  getProject,
  grantProject,
  revokeProject,
  type Member,
  type Project,
  type ProjectMember,
} from '../api/identity'
import { getProtectedRefs, setProtectedRefs } from '../api/git'
import { composeProtectedRef, validProtectedRef } from '../features/protectedRefs'
import { getJSON } from '../api/client'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const workspace = useWorkspaceStore()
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
const orgMembers = ref<Member[]>([])
const orgRole = ref('')
const memberFilter = ref('')
const grantOpen = ref(false)
const inherited = computed(() => orgMembers.value.filter(item => (item.role === 'owner' || item.role === 'admin') && !members.value.some(grant => grant.user_id === item.user_id)))
function displayName(userID: string, username: string) {
  return orgMembers.value.find(item => item.user_id === userID)?.display_name || username
}
const refs = ref<string[]>([])
const refKind = ref<'branch' | 'tag'>('branch')
const refName = ref('')
const trustError = ref('')
const trustBound = ref(true)
const trustWritable = computed(() => canManage(orgRole.value) && trustBound.value)
const hierarchyOn = computed(() => session.can('hierarchy.enabled'))
const branches = computed(() => refs.value.filter(item => item.startsWith('refs/heads/')))
const tags = computed(() => refs.value.filter(item => item.startsWith('refs/tags/')))
const grantable = computed(() => {
  const taken = new Set(members.value.map(item => item.username))
  const needle = memberFilter.value.trim().toLowerCase()
  return orgMembers.value.filter(item => !taken.has(item.username) && (!needle || item.username.includes(needle) || item.display_name.toLowerCase().includes(needle)))
})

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
    const org = await getOrganization(result.body.project.organization_id)
    if (id === route.params.id && org.status === 200) {
      orgMembers.value = org.body.members ?? []
      orgRole.value = org.body.organization.role
    }
    const trusted = await getProtectedRefs(id).catch(() => null)
    if (id === route.params.id && trusted?.status === 200) {
      refs.value = trusted.body.refs ?? []
      trustBound.value = true
      trustError.value = ''
    } else if (id === route.params.id) {
      refs.value = []
      trustBound.value = trusted?.status !== 404
      trustError.value = trusted?.status === 404 ? '' : trusted ? errorText(apiCode(trusted.body) || 'unknown') : errorText('network')
    }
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
      grantOpen.value = false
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

async function saveRefs(next: string[]) {
  if (pending.value || !project.value || !trustWritable.value) return
  pending.value = 'trust'
  trustError.value = ''
  try {
    const result = await setProtectedRefs(session.csrf, project.value.id, next)
    if (result.status === 200) {
      refs.value = result.body.refs ?? next
      return
    }
    trustError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    trustError.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function addRef() {
  const composed = composeProtectedRef(refKind.value, refName.value)
  if (!validProtectedRef(composed) || refs.value.includes(composed)) {
    trustError.value = t('identity.errors.invalid')
    return
  }
  await saveRefs([...refs.value, composed])
  if (!trustError.value) refName.value = ''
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
            {{ workspace.multiple ? project.organization_name + ' · ' : '' }}{{ project.slug }}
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
            <TabsTrigger
              value="trust"
            >
              {{ t('ops.accessSecurity') }}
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
              {{ t(hierarchyOn ? 'ops.hierarchyOn' : 'ops.hierarchyOff') }}
              {{ t('ops.membershipHint') }}
              <RouterLink :to="{name:'project-access',params:{id:project.id}}">{{ t('ops.effectiveLink') }}</RouterLink>
            </p>
            <h2>{{ t('ops.projectMembership') }}</h2>
            <AppButton
              v-if="manage"
              type="button"
              @click="grantOpen = true"
            >
              {{ t('identity.grant') }}
            </AppButton>
            <p
              v-if="members.length === 0 && inherited.length === 0"
              class="summary"
            >
              {{ t('identity.noGrants') }}
            </p>
            <div
              v-else
              class="table-wrap"
            >
              <table>
                <thead>
                  <tr>
                    <th>{{ t('identity.displayName') }}</th>
                    <th>{{ t('identity.username') }}</th>
                    <th>{{ t('identity.role') }}</th>
                    <th>{{ t('ops.source') }}</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="member in inherited"
                    :key="'org-' + member.user_id"
                  >
                    <td>{{ member.display_name }}</td>
                    <td>{{ member.username }}</td>
                    <td>{{ t(`identity.roles.${member.role}`) }}</td>
                    <td>{{ t('ops.inheritedOrg') }}</td>
                    <td />
                  </tr>
                  <tr
                    v-for="member in members"
                    :key="member.user_id"
                  >
                    <td>{{ displayName(member.user_id, member.username) }}</td>
                    <td>{{ member.username }}</td>
                    <td>{{ t(`identity.roles.${member.role}`) }}</td>
                    <td>{{ t('ops.assignmentSource') }}</td>
                    <td>
                      <AppButton
                        v-if="manage"
                        variant="danger"
                        :disabled="!!pending"
                        @click="removeID = member.user_id"
                      >
                        {{ t('identity.revoke') }}
                      </AppButton>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </TabsContent>
          <TabsContent
            class="panel"
            value="trust"
          >
            <h2>{{ t('ops.trustPolicy') }}</h2>
            <p>{{ t('ops.trustSource') }}</p>
            <p>{{ t('ops.protectedResources') }}</p>
            <p>{{ t('ops.providerProtection') }}: {{ t('ops.providerUnknown') }}</p>
            <p
              v-if="trustError"
              class="alert"
              role="alert"
            >
              {{ trustError }}
            </p>
            <p
              v-else-if="!trustBound"
              class="summary"
            >
              {{ t('ops.trustNeedsGit') }}
            </p>
            <template v-if="trustBound">
              <p v-if="!refs.length">
                {{ t('ops.noTrustedRefs') }}
              </p>
              <h3>{{ t('ops.trustedBranches') }}</h3>
              <p
                v-if="!branches.length"
                class="summary"
              >
                {{ t('ops.emptyTrustedBranches') }}
              </p>
              <ul
                v-else
                class="plain-list"
              >
                <li
                  v-for="item in branches"
                  :key="item"
                >
                  <code>{{ item }}</code>
                  <AppButton
                    v-if="trustWritable"
                    variant="danger"
                    :disabled="!!pending"
                    @click="saveRefs(refs.filter(ref => ref !== item))"
                  >
                    {{ t('ops.removeRef') }}
                  </AppButton>
                </li>
              </ul>
              <h3>{{ t('ops.trustedTags') }}</h3>
              <p
                v-if="!tags.length"
                class="summary"
              >
                {{ t('ops.emptyTrustedTags') }}
              </p>
              <ul
                v-else
                class="plain-list"
              >
                <li
                  v-for="item in tags"
                  :key="item"
                >
                  <code>{{ item }}</code>
                  <AppButton
                    v-if="trustWritable"
                    variant="danger"
                    :disabled="!!pending"
                    @click="saveRefs(refs.filter(ref => ref !== item))"
                  >
                    {{ t('ops.removeRef') }}
                  </AppButton>
                </li>
              </ul>
            </template>
            <form
              v-if="trustWritable"
              class="form-row"
              @submit.prevent="addRef"
            >
              <FormField
                :label="t('ops.addRef')"
                name="trust-kind"
              >
                <select
                  id="trust-kind"
                  v-model="refKind"
                >
                  <option value="branch">
                    {{ t('ops.trustedBranches') }}
                  </option>
                  <option value="tag">
                    {{ t('ops.trustedTags') }}
                  </option>
                </select>
              </FormField>
              <FormField
                :label="t('engine.launch.refName')"
                name="trust-ref"
              >
                <input
                  id="trust-ref"
                  v-model="refName"
                  required
                >
              </FormField>
              <AppButton
                type="submit"
                :pending="pending === 'trust'"
              >
                {{ t('ops.addRef') }}
              </AppButton>
            </form>
            <p v-else-if="trustBound">
              {{ t('ops.trustWrite') }}
            </p>
          </TabsContent>
        </TabsRoot>
      </template>
      <AppDrawer
        :open="grantOpen"
        :title="t('ops.grantTitle')"
        :description="t('ops.pickMember')"
        @update:open="grantOpen = $event"
      >
        <form
          class="form-row"
          @submit.prevent="grant"
        >
          <FormField
            :label="t('ops.searchMembers')"
            name="grant-filter"
          >
            <input
              id="grant-filter"
              v-model="memberFilter"
            >
          </FormField>
          <FormField
            :label="t('ops.pickMember')"
            name="grant-username"
            :error="fields.username"
          >
            <select
              id="grant-username"
              v-model="username"
              required
            >
              <option value="">
                {{ t('ops.pickMember') }}
              </option>
              <option
                v-for="member in grantable"
                :key="member.user_id"
                :value="member.username"
              >
                {{ member.display_name }} · {{ member.username }}
              </option>
            </select>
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
      </AppDrawer>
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

<style scoped>
.project-settings .form-row .field { flex: 0 1 16rem; max-width: 20rem; }
.project-settings .panel { display: grid; gap: 12px; }
.project-settings .panel > .btn { justify-self: start; width: max-content; }
</style>
