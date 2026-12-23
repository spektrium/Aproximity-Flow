<script setup lang="ts">
import Breadcrumbs from '../components/Breadcrumbs.vue'
import ResourceProject from '../components/ResourceProject.vue'
import { useResourceForm } from '../composables/resourceForm'
import { useRoute } from 'vue-router'

import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import AppDrawer from '../components/AppDrawer.vue'
import EmptyState from '../components/EmptyState.vue'
import AppIcon from '../components/AppIcon.vue'
import { sendJSON } from '../api/client'
import AppModal from '../components/AppModal.vue'
import { formatDuration, formatStamp } from '../composables/runTime'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import ApprovalPanel from '../components/ApprovalPanel.vue'
import {
  archiveEnvironment, createEnvironment, listApprovals, listDeployments, listEnvironmentAccess, listEnvironments, listLocks, releaseLock, rollbackDeployment, setEnvironmentAccess,
  type ApprovalRecord, type DeploymentRecord, type Environment, type EnvironmentAccess, type LockRecord,
} from '../api/deployments'
import { allows, apiCode, getProject, listProjects, type Project, type ProjectMember } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'

const { t, te, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const toasts = useToasts()
const { csrf } = storeToRefs(session)
const route = useRoute()
const projects = ref<Project[]>([])
const projectID = ref('')
const items = ref<Environment[]>([])
const selected = ref('')
const deployments = ref<DeploymentRecord[]>([])
const currentEnvironment = computed(() => items.value.find(item => item.id === selected.value))
const latestSuccess = computed(() => deployments.value.find(item => item.result === 'succeeded'))
const target = ref<DeploymentRecord>()
const historyLoading = ref(false)
const historyError = ref('')
let refreshGeneration = 0
let historyGeneration = 0
const approvals = ref<ApprovalRecord[]>([])
const locks = ref<LockRecord[]>([])
const ready = ref(false)
const refreshing = ref(false)
const error = ref('')
const pending = ref('')
const name = ref('')
const kind = ref('production')
const description = ref('')
const url = ref('')
const protectedEnv = ref(false)
const drawer = ref(false)
const editing = ref<Environment>()
const original = ref('')
const ru = computed(() => locale.value === 'ru')
const requiredCount = ref(0)
const preventSelf = ref(true)
const ttlSeconds = ref(0)
const allowedRefs = ref('')
const networkProfile = ref('standard')
const separation = ref(false)
const approverUsers = ref('')
const approverGroups = ref('')
const approverIDs = computed(() => approverUsers.value.split('\n').map(value => value.trim()).filter(Boolean))
const extraApprovers = computed(() => approverIDs.value.filter(id => !members.value.some(item => item.user_id === id)))
const releaseTarget = ref<LockRecord>()
const members = ref<ProjectMember[]>([])
const access = ref<EnvironmentAccess[]>([])
const accessUser = ref('')
const accessPermission = ref('approve')
const fields = computed(() => JSON.stringify([name.value,kind.value,url.value,description.value,protectedEnv.value,requiredCount.value,preventSelf.value,ttlSeconds.value,allowedRefs.value,networkProfile.value,separation.value,approverUsers.value,approverGroups.value]))
const gatesForSelection = computed(() => approvals.value.filter(item => item.environment_id === selected.value))
const holds = computed(() => locks.value.filter(item => !item.environment_id || item.environment_id === selected.value))
const search = ref('')
const filtered = computed(() => items.value.filter(item => item.name.includes(search.value.trim().toLowerCase())))
function openForm(item?: Environment) {
  editing.value = item
  error.value = ''
  name.value = item?.name ?? ''
  kind.value = item?.kind ?? 'development'
  description.value = item?.description ?? ''
  url.value = item?.url ?? ''
  protectedEnv.value = item?.protected ?? false
  requiredCount.value = item?.approval_policy?.required_count ?? (protectedEnv.value ? 1 : 0)
  preventSelf.value = item?.approval_policy?.prevent_self ?? protectedEnv.value
  ttlSeconds.value = item?.approval_policy?.ttl_seconds ?? 0
  allowedRefs.value = (item?.allowed_refs ?? []).join('\n')
  networkProfile.value = item?.network_profile ?? 'standard'
  separation.value = item?.approval_policy?.separation_of_duties ?? false
  approverUsers.value = (item?.approval_policy?.users ?? []).join('\n')
  approverGroups.value = (item?.approval_policy?.groups ?? []).join('\n')
  original.value = fields.value
  drawer.value = true
}
function toggleApprover(id: string, checked: boolean) {
  const next = new Set(approverIDs.value)
  if (checked) next.add(id)
  else next.delete(id)
  approverUsers.value = [...next].join('\n')
}
const dirty = () => original.value !== fields.value
useResourceForm(drawer, dirty, closeForm)
function closeForm() {
  if (pending.value || (dirty() && !window.confirm(t('compiler.unsaved')))) return
  drawer.value = false
  error.value = ''
}
const project = computed(() => projects.value.find(item => item.id === projectID.value))
const manager = computed(() => allows(project.value, 'environment.manage'))
const deployer = computed(() => allows(project.value, 'environment.deploy'))
const kinds = ['development', 'testing', 'staging', 'production', 'custom']

onMounted(() => { void load() })

async function load() {
  error.value = ''
  try {
    const listed = await listProjects()
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    projects.value = listed.body.items
    projectID.value ||= projects.value.find(item => item.id === route.query.project)?.id ?? ''
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function refresh() {
  const current = ++refreshGeneration
  const id = projectID.value
  refreshing.value = Boolean(id)
  items.value = []
  deployments.value = []
  approvals.value = []
  locks.value = []
  const previous = selected.value
  selected.value = ''
  if (!id) return
  error.value = ''
  try {
    const [envs, gates, held] = await Promise.all([listEnvironments(id), listApprovals(id), listLocks(id)])
    if (current !== refreshGeneration) return
    if (envs.status === 200 && Array.isArray(envs.body?.items)) items.value = envs.body.items
    else error.value = errorText(apiCode(envs.body) || 'unknown')
    if (gates.status === 200 && Array.isArray(gates.body?.items)) approvals.value = gates.body.items
    if (held.status === 200 && Array.isArray(held.body?.items)) locks.value = held.body.items
    if (gates.status !== 200 || held.status !== 200) error.value ||= errorText(apiCode(gates.status !== 200 ? gates.body : held.body) || 'unknown')
    selected.value = items.value.find(item => item.id === previous)?.id ?? items.value.find(item => item.name === route.query.environment)?.id ?? items.value[0]?.id ?? ''
    if (selected.value) await history()
    const projectMembers = await getProject(id)
    if (current !== refreshGeneration) return
    members.value = projectMembers.status === 200 && Array.isArray(projectMembers.body?.members) ? projectMembers.body.members : []
  } catch {
    if (current === refreshGeneration) error.value = errorText('network')
  } finally {
    if (current === refreshGeneration) refreshing.value = false
  }
}

async function history() {
  const id = selected.value
  const current = ++historyGeneration
  historyLoading.value = Boolean(id)
  historyError.value = ''
  deployments.value = []
  if (!id) return
  try {
    const [result, grants] = await Promise.all([listDeployments(id), listEnvironmentAccess(id)])
    if (current !== historyGeneration) return
    if (result.status === 200 && Array.isArray(result.body?.items)) deployments.value = result.body.items
    else historyError.value = errorText(apiCode(result.body) || 'unknown')
    access.value = grants.status === 200 && Array.isArray(grants.body?.items) ? grants.body.items : []
  } catch {
    if (current === historyGeneration) historyError.value = errorText('network')
  } finally {
    if (current === historyGeneration) historyLoading.value = false
  }
}

function memberName(id: string) {
  return members.value.find(item => item.user_id === id)?.username || id
}

async function saveAccess(next: EnvironmentAccess[]) {
  if (!manager.value || !selected.value || pending.value) return
  pending.value = 'access'
  error.value = ''
  try {
    const result = await setEnvironmentAccess(csrf.value, selected.value, next)
    if (result.status !== 204) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    access.value = next
    toasts.push('success', t('redesign.actionDone'))
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function addAccess() {
  if (!accessUser.value) return
  const next = access.value.filter(item => !(item.subject_kind === 'user' && item.subject_id === accessUser.value && item.permission === accessPermission.value))
  next.push({ subject_kind: 'user', subject_id: accessUser.value, permission: accessPermission.value })
  await saveAccess(next)
}

async function create() {
  if (pending.value || !manager.value || !name.value) return
  pending.value = 'create'
  error.value = ''
  try {
    const item = editing.value
    const body = {
      ...item, latest: undefined, last_success: undefined, name: name.value, kind: kind.value, description: description.value, url: url.value,
      protected: protectedEnv.value, network_profile: networkProfile.value || 'standard',
      allowed_refs: allowedRefs.value.split('\n').map(value => value.trim()).filter(Boolean),
      required_capabilities: item?.required_capabilities ?? [],
      deployment_policy: item?.deployment_policy ?? {},
      approval_policy: {
        ...(item?.approval_policy ?? {}),
        required_count: Number(requiredCount.value) || 0,
        prevent_self: preventSelf.value,
        ttl_seconds: Number(ttlSeconds.value) || 0,
        separation_of_duties: separation.value,
        users: approverUsers.value.split('\n').map(value => value.trim()).filter(Boolean),
        groups: approverGroups.value.split('\n').map(value => value.trim()).filter(Boolean),
      },
    }
    const result = item
      ? await sendJSON<{ environment: Environment }>(`/api/v1/environments/${item.id}`, 'PATCH', body, csrf.value)
      : await createEnvironment(csrf.value, projectID.value, body)
    if (result.status !== (item ? 200 : 201)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    drawer.value = false
    toasts.push('success', t('redesign.actionDone'))
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function confirmAction(action: string, subject: string) {
  return window.confirm(action + ' · ' + subject + '?')
}
async function archive(id: string) {
  if (pending.value || !manager.value) return
  pending.value = id
  error.value = ''
  try {
    const result = await archiveEnvironment(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else {
      toasts.push('success', t('redesign.actionDone'))
      await refresh()
    }
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function heldFor(value?: string) {
  if (!value) return ''
  return formatDuration(Math.max(0, Math.round((Date.now() - new Date(value).getTime()) / 1000)), locale.value)
}

async function unlock(id: string) {
  if (pending.value || !manager.value) return
  pending.value = id
  error.value = ''
  try {
    const held = await listLocks(projectID.value)
    if (held.status !== 200 || !held.body.items.some(item => item.id === id && (item.state === 'held' || item.state === 'unknown'))) {
      error.value = t('states.conflict')
      await refresh()
      return
    }
    const result = await releaseLock(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else {
      toasts.push('success', t('redesign.actionDone'))
      await refresh()
    }
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function rollback(deploymentID: string) {
  if (pending.value || !manager.value || !selected.value) return
  if (target.value?.environment_id !== selected.value || target.value.id !== deploymentID) return
  target.value = undefined
  pending.value = deploymentID
  error.value = ''
  try {
    const result = await rollbackDeployment(csrf.value, selected.value, deploymentID)
    if (result.status !== 202) error.value = errorText(apiCode(result.body) || 'unknown')
    else { toasts.push('success', t('engine.banner.created')); await refresh() }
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
      class="admin-page resource-page"
      :aria-busy="!ready || pending !== ''"
    >
      <Breadcrumbs
        v-if="project"
        :items="[{label: t('nav.projects'), to: '/projects'}, {label: project.name, to: '/projects/' + project.id}, {label: t('deployments.title')}]"
      />
      <header class="page-head">
        <div>
          <h1>{{ t('deployments.title') }}</h1>
          <p class="summary">
            {{ t('deployments.summary') }}
          </p>
        </div>
        <AppButton
          v-if="manager && items.length"
          :disabled="!!pending"
          @click="openForm()"
        >
          <AppIcon name="plus" />{{ t('deployments.create') }}
        </AppButton>
      </header>
      <p
        v-if="error && !drawer"
        class="caption"
        role="alert"
      >
        {{ error }}
        <AppButton
          v-if="!projectID"
          variant="secondary"
          @click="load"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </p>
      <p
        v-if="ready && !projects.length && !error && !route.query.project"
        class="summary"
      >
        {{ t('engine.noProjects') }}
      </p>
      <SkeletonBlock v-if="!ready || refreshing" />
      <ResourceProject
        v-if="!route.query.project && projects.length"
        :items="projects"
      />
      <p
        v-else-if="route.query.project && ready && !projectID && !error"
        class="alert"
        role="alert"
      >
        {{ errorText('forbidden') }}
      </p>
      <form
        v-if="projectID && (items.length || error)"
        class="resource-tools"
        @submit.prevent="refresh"
      >
        <input
          v-if="items.length"
          v-model="search"
          class="app-control"
          type="search"
          :placeholder="t('deployments.name')"
          :aria-label="t('deployments.name')"
        >
        <AppButton
          variant="secondary"
          type="submit"
          :disabled="!!pending"
        >
          <AppIcon name="refresh" />{{ t('status.refresh') }}
        </AppButton>
      </form>
      <AppDrawer
        :open="drawer"
        :title="editing ? (ru ? 'Изменить окружение' : 'Edit environment') : t('deployments.create')"
        :description="project?.name"
        :close-disabled="!!pending"
        @update:open="closeForm"
      >
        <form
          class="resource-form"
          @submit.prevent="create"
        >
          <label>{{ t('deployments.name') }}<input
            v-model="name"
            class="app-control"
            required
            :disabled="!!editing"
            pattern="[a-z][a-z0-9\-]{0,40}"
            placeholder="staging"
          ></label>
          <small>{{ ru ? 'До 41 символа. Начните с латинской строчной буквы, используйте a–z, 0–9 и дефис.' : 'Start with a lowercase letter. Use a–z, 0–9 and hyphens, up to 41 characters.' }}</small>
          <label>{{ t('deployments.kind') }}<select
            v-model="kind"
            class="app-control"
          ><option
            v-for="item in kinds"
            :key="item"
            :value="item"
          >{{ item }}</option></select></label>
          <label>{{ t('deployments.url') }}<input
            v-model="url"
            class="app-control"
            type="url"
            pattern="https?://.+"
            placeholder="https://"
          ></label>
          <label>{{ ru ? 'Описание' : 'Description' }}<textarea
            v-model="description"
            class="app-control"
            maxlength="400"
            rows="3"
          /></label>
          <label class="resource-check"><input
            v-model="protectedEnv"
            type="checkbox"
          >{{ t('deployments.protected') }}</label>
          <label>{{ t('ops.requiredApprovals') }}<input
            v-model.number="requiredCount"
            class="app-control"
            type="number"
            min="0"
            max="20"
          ></label>
          <label class="resource-check"><input
            v-model="preventSelf"
            type="checkbox"
          >{{ t('ops.preventSelf') }}</label>
          <label class="resource-check"><input
            v-model="separation"
            type="checkbox"
          >{{ t('ops.separation') }}</label>
          <fieldset class="approver-picks">
            <legend>{{ t('ops.allowedApprovers') }}</legend>
            <label
              v-for="item in members"
              :key="item.user_id"
              class="resource-check"
            ><input
              type="checkbox"
              :checked="approverIDs.includes(item.user_id)"
              @change="toggleApprover(item.user_id, ($event.target as HTMLInputElement).checked)"
            >{{ item.username }} · {{ item.role }}</label>
            <p
              v-if="extraApprovers.length"
              class="caption"
            >
              {{ extraApprovers.join(', ') }}
            </p>
            <p
              v-if="!members.length"
              class="caption"
            >
              {{ t('ops.approverMembersEmpty') }}
            </p>
          </fieldset>
          <label>{{ t('ops.allowedGroups') }}<textarea
            v-model="approverGroups"
            class="app-control"
            rows="3"
          /></label>
          <label>{{ t('ops.approvalTTL') }}<input
            v-model.number="ttlSeconds"
            class="app-control"
            type="number"
            min="0"
          ></label>
          <label>{{ t('ops.allowedRefs') }}<textarea
            v-model="allowedRefs"
            class="app-control"
            rows="3"
          /></label>
          <label>{{ t('ops.networkProfile') }}<input
            v-model="networkProfile"
            class="app-control"
          ></label>
          <details v-if="editing?.deployment_policy">
            <summary>{{ t('ops.deploymentPolicy') }}</summary>
            <pre class="caption">{{ JSON.stringify(editing.deployment_policy, null, 2) }}</pre>
          </details>
          <small>{{ ru ? 'Тип окружения сам по себе не включает защиту. Неизвестные поля политики сохраняются.' : 'Environment kind does not enable protection by itself. Unknown policy fields are preserved.' }}</small>
          <p
            v-if="error"
            role="alert"
            class="alert"
          >
            {{ error }}
          </p>
          <div class="modal-actions">
            <AppButton
              variant="secondary"
              :disabled="!!pending"
              @click="closeForm"
            >
              {{ t('identity.cancel') }}
            </AppButton>
            <AppButton
              type="submit"
              :pending="!!pending"
            >
              {{ editing ? t('deployments.save') : t('deployments.create') }}
            </AppButton>
          </div>
        </form>
      </AppDrawer>
      <EmptyState
        v-if="ready && !refreshing && projectID && !items.length && !error"
        class="resource-empty"
        :title="t('deployments.empty')"
        :body="ru ? 'Добавьте цель развёртывания, чтобы отслеживать версии, согласования и блокировки.' : 'Add a deployment target to track releases, approvals and locks.'"
      >
        <template #icon>
          <AppIcon
            name="rocket"
            :size="32"
          />
        </template>
        <AppButton
          v-if="manager"
          @click="openForm()"
        >
          <AppIcon name="plus" />{{ t('deployments.create') }}
        </AppButton>
        <a
          href="https://github.com/spektrium/Aproximity-Flow/blob/main/docs/adr/0021-deployments-and-execution.md"
          target="_blank"
          rel="noopener noreferrer"
        >{{ ru ? 'Документация' : 'Documentation' }}</a>
      </EmptyState>
      <p v-if="items.length && !filtered.length">
        {{ t('redesign.noFiltered') }}
      </p>
      <div
        v-if="filtered.length"
        class="table-wrap panel"
      >
        <table class="runner-table">
          <thead>
            <tr>
              <th>{{ t('deployments.name') }}</th>
              <th>{{ t('deployments.kind') }}</th>
              <th>{{ t('deployments.protected') }}</th>
              <th>{{ t('deployments.result') }}</th><th>{{ t('deployments.latest') }}</th><th>{{ t('deployments.url') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in filtered"
              :key="item.id"
              :class="{ selected: item.id === selected }"
            >
              <td>
                <button
                  type="button"
                  class="link-button"
                  @click="selected = item.id; history()"
                >
                  {{ item.name }}
                </button>
                <span
                  v-if="item.archived"
                  class="caption"
                >{{ t('states.archived') }}</span>
                <div
                  v-if="approvals.some(a => a.environment_id === item.id && a.status === 'pending')"
                  class="caption"
                >
                  {{ t('deployments.approvals') }} · {{ approvals.filter(a => a.environment_id === item.id && a.status === 'pending').length }}
                </div>
                <div
                  v-if="locks.some(l => l.environment_id === item.id)"
                  class="caption"
                >
                  {{ t('states.locked') }}
                </div>
              </td>
              <td :data-label="t('deployments.kind')">
                {{ item.kind }}
              </td>
              <td :data-label="t('deployments.protected')">
                {{ item.protected ? t('status.yes') : t('status.no') }}
              </td>
              <td :data-label="t('deployments.result')">
                <template v-if="item.latest">
                  <RouterLink :to="{name:'pipeline',params:{id:item.latest.pipeline_id},query:{job:item.latest.job_id}}">{{ te('engine.state.'+item.latest.result) ? t('engine.state.'+item.latest.result) : item.latest.result }} · {{ item.latest.commit_sha?.slice(0,8) || item.latest.pipeline_id.slice(0,8) }}</RouterLink><div class="caption">
                    {{ formatStamp(item.latest.created_at,locale) }}
                  </div>
                </template><span v-else>—</span>
              </td>
              <td :data-label="t('deployments.latest')">
                <template v-if="item.last_success">
                  {{ item.last_success.commit_sha?.slice(0,8) || item.last_success.pipeline_id.slice(0,8) }}<div class="caption">
                    {{ formatStamp(item.last_success.created_at,locale) }}
                  </div>
                </template><span v-else>—</span>
              </td>
              <td :data-label="t('deployments.url')">
                <a
                  v-if="item.url"
                  :href="item.url"
                  target="_blank"
                  rel="noopener noreferrer"
                >{{ item.url }}</a><span v-else>—</span>
              </td>
              <td>
                <AppButton
                  v-if="manager && !item.archived"
                  variant="secondary"
                  size="sm"
                  @click="openForm(item)"
                >
                  {{ ru ? 'Изменить' : 'Edit' }}
                </AppButton>
                <AppButton
                  v-if="manager && !item.archived"
                  variant="secondary"
                  size="sm"
                  type="button"
                  :disabled="pending !== ''"
                  @click="confirmAction(t('deployments.archive'),item.name) && archive(item.id)"
                >
                  {{ pending === item.id ? t('deployments.pending') : t('deployments.archive') }}
                </AppButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <section
        v-if="selected"
        class="panel"
      >
        <h2>{{ t('deployments.history') }} · {{ currentEnvironment?.name }}</h2>
        <p
          v-if="currentEnvironment?.description"
          class="summary"
        >
          {{ currentEnvironment?.description }}
        </p>
        <p v-if="historyLoading">
          {{ t('deployments.pending') }}
        </p>
        <p
          v-else-if="historyError"
          role="alert"
        >
          {{ historyError }}
          <AppButton
            variant="secondary"
            @click="history"
          >
            {{ t('status.refresh') }}
          </AppButton>
        </p>
        <p
          v-else-if="!deployments.length"
          class="summary"
        >
          {{ t('deployments.noHistory') }}
        </p>
        <div
          v-else
          class="deployment-history"
        >
          <table class="runner-table">
            <thead>
              <tr>
                <th>{{ t('deployments.result') }}</th>
                <th>{{ t('deployments.health') }}</th>
                <th>{{ t('deployments.source') }}</th>
                <th>{{ t('deployments.started') }}</th>
                <th>SHA</th>
                <th />
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="item in deployments"
                :key="item.id"
              >
                <td :data-label="t('deployments.result')">
                  {{ te(`engine.state.${item.result}`) ? t(`engine.state.${item.result}`) : item.result }}
                  <strong v-if="latestSuccess?.id === item.id">{{ t('deployments.latest') }}</strong>
                </td>
                <td :data-label="t('deployments.health')">
                  {{ te(`deployments.check.${item.health}`) ? t(`deployments.check.${item.health}`) : item.health }}
                </td>
                <td :data-label="t('deployments.source')">
                  <RouterLink :to="{ name: 'pipeline', params: { id: item.pipeline_id }, query: { job: item.job_id } }">
                    {{ item.pipeline_id.slice(0, 8) }} / {{ item.job_id.slice(0, 8) }}
                  </RouterLink>
                </td>
                <td :data-label="t('deployments.started')">
                  {{ formatStamp(item.started_at || item.created_at, locale) }}
                </td>
                <td data-label="SHA">
                  <code>{{ item.commit_sha ? item.commit_sha.slice(0, 12) : '—' }}</code>
                </td>
                <td>
                  <AppButton
                    v-if="deployer && item.result === 'succeeded'"
                    type="button"
                    :disabled="pending !== ''"
                    @click="target = item"
                  >
                    {{ pending === item.id ? t('deployments.pending') : t('deployments.rollback') }}
                  </AppButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <AppModal
          :open="Boolean(target)"
          :title="t('deployments.rollback')"
          :description="t('deployments.confirmRollback', { source: target?.commit_sha || target?.pipeline_id })"
          @update:open="!$event && (target = undefined)"
        >
          <div class="modal-actions">
            <AppButton
              variant="secondary"
              @click="target = undefined"
            >
              {{ t('identity.cancel') }}
            </AppButton>
            <AppButton
              variant="danger"
              @click="target && rollback(target.id)"
            >
              {{ t('deployments.rollback') }}
            </AppButton>
          </div>
        </AppModal>
      </section>
      <section
        v-if="gatesForSelection.length"
        class="panel"
      >
        <h2>{{ t('deployments.approvals') }} · {{ currentEnvironment?.name }}</h2>
        <ul class="gate-list">
          <li
            v-for="item in gatesForSelection"
            :key="item.id"
          >
            <ApprovalPanel
              :item="item"
              @decided="refresh"
            />
          </li>
        </ul>
      </section>
      <section
        v-if="selected"
        class="panel"
      >
        <h2>{{ t('ops.environmentAccess') }} · {{ currentEnvironment?.name }}</h2>
        <p class="summary">
          {{ t('ops.environmentAccessHint') }}
        </p>
        <ul
          v-if="access.length"
          class="gate-list"
        >
          <li
            v-for="item in access"
            :key="item.subject_kind + item.subject_id + item.permission"
          >
            <strong>{{ item.subject_kind === 'user' ? memberName(item.subject_id) : item.subject_id }}</strong>
            <span>{{ item.permission }}</span>
            <AppButton
              v-if="manager"
              type="button"
              variant="outline"
              :disabled="pending !== ''"
              @click="saveAccess(access.filter(grant => grant !== item))"
            >
              {{ t('ops.removeRef') }}
            </AppButton>
          </li>
        </ul>
        <p
          v-else
          class="summary"
        >
          {{ t('ops.environmentAccessEmpty') }}
        </p>
        <form
          v-if="manager"
          class="resource-tools"
          @submit.prevent="addAccess"
        >
          <label>{{ t('ops.pickProjectMember') }}
            <select
              v-model="accessUser"
              class="app-control"
            >
              <option value="">
                {{ t('ops.pickProjectMember') }}
              </option>
              <option
                v-for="item in members"
                :key="item.user_id"
                :value="item.user_id"
              >
                {{ item.username }} · {{ item.role }}
              </option>
            </select>
          </label>
          <label>{{ t('ops.environmentPermission') }}
            <select
              v-model="accessPermission"
              class="app-control"
            >
              <option value="approve">approve</option>
              <option value="deploy">deploy</option>
              <option value="manage">manage</option>
            </select>
          </label>
          <AppButton
            type="submit"
            :disabled="pending !== '' || !accessUser"
          >
            {{ t('ops.grantEnvironmentAccess') }}
          </AppButton>
        </form>
      </section>
      <section
        v-if="holds.length"
        class="panel"
      >
        <h2>{{ t('deployments.locks') }}</h2>
        <ul class="gate-list">
          <li
            v-for="item in holds"
            :key="item.id"
          >
            <strong>{{ item.kind === 'environment' ? t('ops.lockTypeEnvironment') : t('ops.lockTypeConcurrency') }}</strong>
            <span>{{ item.environment_id ? currentEnvironment?.name : project?.name }}</span>
            <span>{{ item.job_name || '—' }}</span>
            <span>{{ item.state === 'held' ? t('states.locked') : t('engine.state.unknown') }}</span>
            <span v-if="item.acquired_at">{{ formatStamp(item.acquired_at, locale) }}</span>
            <span v-if="item.acquired_at">{{ t('ops.lockDuration') }} {{ heldFor(item.acquired_at) }}</span>
            <span v-if="item.reason">{{ item.reason }}</span>
            <details>
              <summary>{{ t('ops.lockDetails') }}</summary>
              <code>{{ item.lock_key }}</code>
              <code>{{ item.id }}</code>
              <RouterLink
                v-if="item.pipeline_id"
                :to="{ name: 'pipeline', params: { id: item.pipeline_id }, query: item.holder_job_id ? { job: item.holder_job_id } : {} }"
              >
                {{ t('deployments.source') }}
              </RouterLink>
            </details>
            <AppButton
              v-if="manager"
              type="button"
              :disabled="pending !== ''"
              @click="releaseTarget = item"
            >
              {{ t('deployments.release') }}
            </AppButton>
          </li>
        </ul>
      </section>
    </section>
    <AppModal
      :open="!!releaseTarget"
      :title="t('deployments.release')"
      :description="t('ops.forceReleaseBody')"
      @update:open="!$event && (releaseTarget = undefined)"
    >
      <p v-if="releaseTarget">
        {{ releaseTarget.kind === 'environment' ? t('ops.lockTypeEnvironment') : t('ops.lockTypeConcurrency') }}
        · {{ releaseTarget.job_name || releaseTarget.lock_key }}
      </p>
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          @click="releaseTarget = undefined"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :disabled="pending !== ''"
          @click="releaseTarget && unlock(releaseTarget.id).then(() => { releaseTarget = undefined })"
        >
          {{ t('deployments.release') }}
        </AppButton>
      </div>
    </AppModal>
  </AuthGate>
</template>

<style scoped>
.gate-list { padding: 0; margin: 0; list-style: none; }
.gate-list li, .gate-context, .gate-list label { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.gate-list li { padding: 12px 0; }
.gate-list li + li { border-top: 1px solid var(--af-border); }
.gate-context, .plan-review { flex: 1 1 100%; min-width: 0; }
.gate-context span { color: var(--af-muted); }
.gate-list label { min-width: 0; flex: 0 1 400px; }
.gate-list label .app-control { min-width: 0; flex: 1 1 180px; margin: 0; }

.deployment-history { max-width: 100%; overflow-x: auto; }
.deployment-history td { white-space: nowrap; }
.deployment-history strong { display: block; color: var(--af-primary); font-size: 12px; }
.plan-review { overflow-wrap: anywhere; margin-block: .5rem; }
.approver-picks { display: grid; gap: 6px; margin: 0; padding: 8px 0 0; border: 0; }
.approver-picks legend { padding: 0; font-weight: 600; }
</style>
