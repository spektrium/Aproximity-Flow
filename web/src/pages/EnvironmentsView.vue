<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppModal from '../components/AppModal.vue'
import { formatStamp } from '../composables/runTime'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import {
  archiveEnvironment, createEnvironment, decideApproval, listApprovals, listDeployments, listEnvironments, listLocks, releaseLock, rollbackDeployment,
  type ApprovalRecord, type DeploymentRecord, type Environment, type LockRecord,
} from '../api/deployments'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'

const { t, te, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const toasts = useToasts()
const { csrf } = storeToRefs(session)
const projects = ref<Project[]>([])
const projectID = ref('')
const items = ref<Environment[]>([])
const selected = ref('')
const deployments = ref<DeploymentRecord[]>([])
const latestSuccess = computed(() => deployments.value.find(item => item.result === 'succeeded'))
const target = ref<DeploymentRecord>()
const historyLoading = ref(false)
const historyError = ref('')
let revision = 0
const approvals = ref<ApprovalRecord[]>([])
const locks = ref<LockRecord[]>([])
const ready = ref(false)
const error = ref('')
const pending = ref('')
const name = ref('')
const kind = ref('production')
const description = ref('')
const url = ref('')
const protectedEnv = ref(false)
const comment = ref('')
const project = computed(() => projects.value.find(item => item.id === projectID.value))
const manager = computed(() => project.value ? canManage(project.value.role) : false)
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
    projectID.value ||= projects.value[0]?.id ?? ''
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function refresh() {
  const current = ++revision
  const id = projectID.value
  items.value = []
  deployments.value = []
  approvals.value = []
  locks.value = []
  selected.value = ''
  if (!id) return
  error.value = ''
  try {
    const [envs, gates, held] = await Promise.all([listEnvironments(id), listApprovals(id), listLocks(id)])
    if (current !== revision) return
    if (envs.status === 200 && Array.isArray(envs.body?.items)) items.value = envs.body.items
    else error.value = errorText(apiCode(envs.body) || 'unknown')
    if (gates.status === 200 && Array.isArray(gates.body?.items)) approvals.value = gates.body.items
    if (held.status === 200 && Array.isArray(held.body?.items)) locks.value = held.body.items
    selected.value = items.value[0]?.id ?? ''
    if (selected.value) await history()
  } catch {
    error.value = errorText('network')
  }
}

async function history() {
  const id = selected.value
  const current = ++revision
  historyLoading.value = Boolean(id)
  historyError.value = ''
  deployments.value = []
  if (!id) return
  try {
    const result = await listDeployments(id)
    if (current !== revision) return
    if (result.status === 200 && Array.isArray(result.body?.items)) deployments.value = result.body.items
    else historyError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current === revision) historyError.value = errorText('network')
  } finally {
    if (current === revision) historyLoading.value = false
  }
}

async function create() {
  if (pending.value || !manager.value || !name.value) return
  pending.value = 'create'
  error.value = ''
  try {
    const result = await createEnvironment(csrf.value, projectID.value, {
      name: name.value, kind: kind.value, description: description.value, url: url.value, protected: protectedEnv.value, network_profile: 'standard',
      approval_policy: protectedEnv.value ? { required_count: 1, prevent_self: true } : { required_count: 0, prevent_self: false },
    })
    if (result.status !== 201) error.value = errorText(apiCode(result.body) || 'unknown')
    else {
      toasts.push('success', t('redesign.actionDone'))
      name.value = ''
      description.value = ''
      url.value = ''
      protectedEnv.value = false
    }
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function archive(id: string) {
  if (pending.value || !manager.value) return
  pending.value = id
  error.value = ''
  try {
    const result = await archiveEnvironment(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else toasts.push('success', t('redesign.actionDone'))
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function decide(id: string, decision: 'approve' | 'reject') {
  if (pending.value) return
  pending.value = id
  error.value = ''
  try {
    const result = await decideApproval(csrf.value, id, decision, comment.value)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else toasts.push('success', t('redesign.actionDone'))
    comment.value = ''
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function unlock(id: string) {
  if (pending.value || !manager.value) return
  pending.value = id
  error.value = ''
  try {
    const result = await releaseLock(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else toasts.push('success', t('redesign.actionDone'))
    await refresh()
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
    else toasts.push('success', t('engine.banner.created'))
    await refresh()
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
      class="admin-page"
      :aria-busy="!ready || pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('deployments.title') }}</h1>
          <p class="summary">
            {{ t('deployments.summary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="caption"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="ready && !projects.length"
        class="summary"
      >
        {{ t('deployments.empty') }}
      </p>
      <form
        v-if="projects.length"
        class="page-head"
        @submit.prevent="refresh"
      >
        <label>
          <span class="caption">{{ t('nav.projects') }}</span>
          <select
            v-model="projectID"
            class="app-control"
            @change="refresh"
          >
            <option
              v-for="item in projects"
              :key="item.id"
              :value="item.id"
            >{{ item.name }}</option>
          </select>
        </label>
      </form>
      <form
        v-if="manager"
        class="panel"
        @submit.prevent="create"
      >
        <h2>{{ t('deployments.create') }}</h2>
        <label>{{ t('deployments.name') }} <input
          v-model="name"
          class="app-control"
          required
          pattern="[a-z][a-z0-9-]{0,40}"
        ></label>
        <label>{{ t('deployments.kind') }}
          <select
            v-model="kind"
            class="app-control"
          >
            <option
              v-for="item in kinds"
              :key="item"
              :value="item"
            >{{ item }}</option>
          </select>
        </label>
        <label>{{ t('deployments.url') }} <input
          v-model="url"
          class="app-control"
          type="url"
        ></label>
        <label><input
          v-model="protectedEnv"
          type="checkbox"
        > {{ t('deployments.protected') }}</label>
        <AppButton
          type="submit"
          :disabled="pending !== ''"
        >
          {{ pending === 'create' ? t('deployments.pending') : t('deployments.create') }}
        </AppButton>
      </form>
      <p
        v-if="ready && projectID && !items.length"
        class="summary"
      >
        {{ t('deployments.empty') }}
      </p>
      <div
        v-if="items.length"
        class="table-wrap panel"
      >
        <table>
          <thead>
            <tr>
              <th>{{ t('deployments.name') }}</th>
              <th>{{ t('deployments.kind') }}</th>
              <th>{{ t('deployments.protected') }}</th>
              <th>{{ t('deployments.url') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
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
              </td>
              <td>{{ item.kind }}</td>
              <td>{{ item.protected ? t('status.yes') : t('status.no') }}</td>
              <td>{{ item.url }}</td>
              <td>
                <AppButton
                  v-if="manager && !item.archived"
                  type="button"
                  :disabled="pending !== ''"
                  @click="archive(item.id)"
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
        <h2>{{ t('deployments.history') }} · {{ items.find(env => env.id === selected)?.name }}</h2>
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
          <table>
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
                <td>
                  {{ te(`engine.state.${item.result}`) ? t(`engine.state.${item.result}`) : item.result }}
                  <strong v-if="latestSuccess?.id === item.id">{{ t('deployments.latest') }}</strong>
                </td>
                <td>{{ te(`deployments.check.${item.health}`) ? t(`deployments.check.${item.health}`) : item.health }}</td>
                <td>
                  <RouterLink :to="{ name: 'pipeline', params: { id: item.pipeline_id }, query: { job: item.job_id } }">
                    {{ item.pipeline_id.slice(0, 8) }} / {{ item.job_id.slice(0, 8) }}
                  </RouterLink>
                </td>
                <td>{{ formatStamp(item.started_at || item.created_at, locale) }}</td>
                <td><code>{{ item.commit_sha ? item.commit_sha.slice(0, 12) : '—' }}</code></td>
                <td>
                  <AppButton
                    v-if="manager && item.result === 'succeeded'"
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
      <section class="panel">
        <h2>{{ t('deployments.approvals') }}</h2>
        <label>{{ t('deployments.comment') }} <input
          v-model="comment"
          class="app-control"
          maxlength="500"
        ></label>
        <p
          v-if="!approvals.length"
          class="summary"
        >
          {{ t('deployments.empty') }}
        </p>
        <ul v-else>
          <li
            v-for="item in approvals"
            :key="item.id"
          >
            {{ item.status }} · {{ item.commit_sha ? item.commit_sha.slice(0, 12) : '' }}
            <div
              v-if="item.infrastructure_plan"
              class="plan-review"
            >
              <strong>{{ item.infrastructure_plan.state_name }} · {{ item.infrastructure_plan.producer_job }}</strong>
              <p>
                {{ item.infrastructure_plan.report.tool }} {{ item.infrastructure_plan.report.version }} ·
                {{ t('planReview.counts', item.infrastructure_plan.report) }}
              </p>
              <p
                v-if="item.infrastructure_plan.report.delete || item.infrastructure_plan.report.replace"
                class="alert"
                role="status"
              >
                {{ t('planReview.destructive') }}
              </p>
              <p><code :title="item.infrastructure_plan.sha256">{{ item.infrastructure_plan.sha256 }}</code></p>
              <p>{{ t('planReview.published') }} {{ new Date(item.infrastructure_plan.published_at).toLocaleString() }}</p>
              <p>{{ t('states.expires') }} {{ new Date(item.expires_at || item.infrastructure_plan.expires_at).toLocaleString() }}</p>
            </div>
            <AppButton
              v-if="item.can_approve"
              type="button"
              :disabled="pending !== ''"
              @click="decide(item.id, 'approve')"
            >
              {{ t('deployments.approve') }}
            </AppButton>
            <AppButton
              v-if="item.can_reject"
              type="button"
              :disabled="pending !== ''"
              @click="decide(item.id, 'reject')"
            >
              {{ t('deployments.reject') }}
            </AppButton>
          </li>
        </ul>
      </section>
      <section class="panel">
        <h2>{{ t('deployments.locks') }}</h2>
        <p
          v-if="!locks.length"
          class="summary"
        >
          {{ t('deployments.empty') }}
        </p>
        <ul v-else>
          <li
            v-for="item in locks"
            :key="item.id"
          >
            {{ item.lock_key }} · {{ item.state }}
            <AppButton
              v-if="manager"
              type="button"
              :disabled="pending !== ''"
              @click="unlock(item.id)"
            >
              {{ t('deployments.release') }}
            </AppButton>
          </li>
        </ul>
      </section>
    </section>
  </AuthGate>
</template>

<style scoped>
.deployment-history { max-width: 100%; overflow-x: auto; }
.deployment-history td { white-space: nowrap; }
.deployment-history strong { display: block; color: var(--af-primary); font-size: 12px; }
.plan-review { overflow-wrap: anywhere; margin-block: .5rem; }
</style>
