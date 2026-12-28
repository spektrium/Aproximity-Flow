<script setup lang="ts">
import ResourceProject from '../components/ResourceProject.vue'
import { useRoute, useRouter } from 'vue-router'

import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import ErrorState from '../components/ErrorState.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { getJSON, isFeatureList } from '../api/client'
import { allows, apiCode, listProjects, type Project } from '../api/identity'
import {
  archiveState, createState, forceUnlockState, issueStateCredential, listStates, listStateVersions, restoreState,
  revokeStateCredential, statePath, type InfrastructureState, type StateCredential, type StateVersion,
} from '../api/states'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const booting = ref(true)
const enabled = ref(false)
const loading = ref(false)
const historyLoading = ref(false)
const pending = ref(false)
const error = ref('')
const saved = ref(false)
const route = useRoute()
const router = useRouter()
const projects = ref<Project[]>([])
const project = ref('')
const stateName = ref('')
const states = ref<InfrastructureState[]>([])
const versions = ref<StateVersion[]>([])
const selected = ref('')
const state = computed(() => states.value.find(item => item.name === selected.value))
const credential = ref<StateCredential>()
const writable = ref(false)
const current = computed(() => projects.value.find(item => item.id === project.value))
const canManageState = computed(() => allows(current.value, 'state.manage'))
const canWriteState = computed(() => allows(current.value, 'state.write'))
const canUnlockState = computed(() => allows(current.value, 'state.force_unlock'))
const minutes = ref(60)
const confirmation = ref<{ kind: 'restore' | 'unlock' | 'archive'; id: string }>()
const confirmTitle = computed(() => {
  switch (confirmation.value?.kind) {
    case 'restore': return t('states.restore')
    case 'unlock': return t('states.forceUnlock')
    default: return t(state.value?.archived_at ? 'states.unarchive' : 'states.archive')
  }
})
const confirmBody = computed(() => {
  switch (confirmation.value?.kind) {
    case 'restore': return t('states.restoreBody')
    case 'unlock': return t('ops.forceUnlockBody')
    default: return t(state.value?.archived_at ? 'states.unarchiveBody' : 'states.archiveBody')
  }
})
const address = computed(() => new URL(statePath(project.value, selected.value), window.location.origin).href)
const date = (value: string) => new Date(value).toLocaleString(locale.value)
let listGeneration = 0
let historyGeneration = 0

function describe(status: number, body: unknown) {
  if (status === 423 || status === 409) return t('states.conflict')
  if (status === 400) return t('states.invalid')
  if (status === 507) return t('states.quota')
  if (status === 503) return t('states.unavailable')
  return errorText(apiCode(body) || 'unknown')
}

async function setup() {
  booting.value = true
  error.value = ''
  try {
    const features = await getJSON<unknown>('/api/v1/features')
    if (features.status !== 200 || !isFeatureList(features.body)) {
      error.value = describe(features.status, features.body)
      return
    }
    enabled.value = features.body.items.some(item => item.id === 'infrastructure.states' && item.enabled)
    if (!enabled.value) return
    const response = await listProjects()
    if (response.status !== 200) {
      error.value = describe(response.status, response.body)
      return
    }
    projects.value = response.body.items.filter(item => allows(item, 'state.read'))
    project.value = projects.value.find(item => item.id === route.query.project)?.id ?? ''
    if (project.value) await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    booting.value = false
  }
}

async function refresh() {
  const ticket = ++listGeneration
  loading.value = true
  try {
    const response = await listStates(project.value)
    if (ticket !== listGeneration) return
    if (response.status !== 200 || !Array.isArray(response.body)) {
      error.value = describe(response.status, response.body)
      return
    }
    states.value = response.body
    if (state.value) await history()
  } catch {
    if (ticket === listGeneration) error.value = errorText('network')
  } finally {
    if (ticket === listGeneration) loading.value = false
  }
}

async function history() {
  const ticket = ++historyGeneration
  versions.value = []
  historyLoading.value = true
  try {
    const response = await listStateVersions(project.value, selected.value)
    if (ticket !== historyGeneration) return
    if (response.status === 200 && Array.isArray(response.body)) versions.value = response.body
    else error.value = describe(response.status, response.body)
  } catch {
    if (ticket === historyGeneration) error.value = errorText('network')
  } finally {
    if (ticket === historyGeneration) historyLoading.value = false
  }
}

function choose(name: string) {
  error.value = ''
  saved.value = false
  credential.value = undefined
  selected.value = name
  void history()
}



async function perform(action: 'create' | 'issue' | 'revoke' | 'restore' | 'unlock' | 'archive') {
  if (pending.value) return
  pending.value = true
  error.value = ''
  saved.value = false
  const id = confirmation.value?.id ?? ''
  try {
    const args = [project.value, selected.value] as const
    switch (action) {
      case 'create': {
        const result = await createState(project.value, stateName.value, session.csrf)
        if (result.status !== 201) {
          error.value = describe(result.status, result.body)
          return
        }
        selected.value = result.body.name
        stateName.value = ''
        credential.value = undefined
        break
      }
      case 'issue': {
        const result = await issueStateCredential(...args, writable.value, minutes.value, session.csrf)
        if (result.status === 201) credential.value = result.body
        else error.value = describe(result.status, result.body)
        return
      }
      case 'revoke': {
        if (!credential.value) return
        const result = await revokeStateCredential(...args, credential.value.id, session.csrf)
        if (result.status === 204) {
          credential.value = undefined
          saved.value = true
        } else error.value = describe(result.status, result.body)
        return
      }
      case 'archive': {
        const result = await archiveState(...args, !state.value?.archived_at, session.csrf)
        if (result.status !== 204) {
          error.value = describe(result.status, result.body)
          return
        }
        credential.value = undefined
        break
      }
      case 'restore':
      case 'unlock': {
        if (action === 'unlock') {
          await refresh()
          if (!state.value?.locked || state.value.lock_id !== id) {
            error.value = t('states.conflict')
            return
          }
        }
        const operation = action === 'restore' ? restoreState : forceUnlockState
        const result = await operation(...args, id, session.csrf)
        if (result.status !== 204) {
          error.value = describe(result.status, result.body)
          await refresh()
          return
        }
        break
      }
    }
    await refresh()
    saved.value = true
  } catch {
    error.value = errorText('network')
  } finally {
    confirmation.value = undefined
    pending.value = false
  }
}

onMounted(() => { void setup() })
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="booting || loading || pending"
    >
      <header class="page-head">
        <h1>{{ t('states.title') }}</h1>
      </header>
      <SkeletonBlock v-if="booting" />
      <ErrorState
        v-else-if="error && (!enabled || !project)"
        :message="error"
        @retry="setup"
      />
      <p
        v-else-if="!enabled"
        class="summary"
      >
        {{ t('states.unavailable') }}
      </p>
      <ResourceProject
        v-else-if="!route.query.project && projects.length"
        :items="projects"
      />
      <p
        v-else-if="route.query.project && !project"
        class="alert"
        role="alert"
      >
        {{ errorText('forbidden') }}
      </p>
      <p
        v-else-if="!project"
        class="summary"
      >
        {{ t('states.noAccess') }}
      </p>
      <template v-else>
        <div class="state-tools">
          <label
            v-if="!route.query.project"
            class="field"
          >
            {{ t('engine.project') }}
            <AppSelect
              :model-value="project"
              :label="t('engine.project')"
              :options="projects.map(item => ({ value: item.id, label: item.name }))"
              @update:model-value="value => { project = value; router.push({ query: { project: value } }) }"
            />
          </label>
          <AppButton
            variant="secondary"
            :disabled="pending"
            :pending="loading"
            @click="error = ''; refresh()"
          >
            {{ t('status.refresh') }}
          </AppButton>
          <form
            v-if="canManageState"
            class="state-create"
            @submit.prevent="perform('create')"
          >
            <label class="field">
              <span class="sr-only">{{ t('states.newName') }}</span>
              <input
                v-model.trim="stateName"
                required
                maxlength="63"
                pattern="[a-zA-Z0-9][a-zA-Z0-9_.\-]{0,62}"
                :placeholder="t('states.newName')"
                :aria-label="t('states.newName')"
                :disabled="pending"
              >
            </label>
            <AppButton
              type="submit"
              :disabled="loading || pending"
            >
              {{ t('states.create') }}
            </AppButton>
          </form>
        </div>
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <p
          v-if="saved"
          role="status"
        >
          {{ t('states.saved') }}
        </p>
        <SkeletonBlock v-if="loading && !states.length" />
        <p
          v-else-if="!states.length"
          class="summary"
        >
          {{ t('states.empty') }}
        </p>
        <div
          v-else
          class="table-wrap panel"
        >
          <table>
            <thead>
              <tr><th>{{ t('states.state') }}</th><th>{{ t('states.serial') }}</th><th>{{ t('states.lock') }}</th><th>{{ t('ops.lockTypeState') }}</th></tr>
            </thead>
            <tbody>
              <tr
                v-for="item in states"
                :key="item.id"
              >
                <td>
                  <AppButton
                    variant="secondary"
                    :disabled="pending"
                    :pressed="selected === item.name"
                    @click="choose(item.name)"
                  >
                    {{ item.name }}
                  </AppButton>
                </td>
                <td>{{ item.serial ?? '—' }}</td>
                <td>{{ t(item.archived_at ? 'states.archived' : item.locked ? 'states.locked' : 'states.unlocked') }}</td>
                <td>
                  <template v-if="item.locked">
                    {{ item.lock_job || item.lock_who || t('engine.state.unknown') }}
                    <details>
                      <summary>{{ t('ops.lockDetails') }}</summary>
                      <div>{{ t('ops.lockTypeState') }}</div>
                      <code v-if="item.lock_id">{{ item.lock_id }}</code>
                      <div v-if="item.lock_operation">
                        {{ item.lock_operation }}
                      </div>
                      <div v-if="item.lock_created">
                        {{ date(item.lock_created) }}
                      </div>
                      <RouterLink
                        v-if="item.lock_pipeline_id"
                        :to="{ name: 'pipeline', params: { id: item.lock_pipeline_id } }"
                      >
                        {{ t('deployments.source') }}
                      </RouterLink>
                    </details>
                  </template>
                  <span v-else>—</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <template v-if="state">
          <div class="state-tools">
            <h2>{{ state.name }} · {{ t('states.history') }}</h2>
            <AppButton
              v-if="canManageState && !state.locked"
              variant="secondary"
              :disabled="pending"
              @click="confirmation = { kind: 'archive', id: state.id }"
            >
              {{ t(state.archived_at ? 'states.unarchive' : 'states.archive') }}
            </AppButton>
            <AppButton
              v-if="canUnlockState && state.lock_id"
              variant="secondary"
              :disabled="pending"
              @click="confirmation = { kind: 'unlock', id: state.lock_id }"
            >
              {{ t('states.forceUnlock') }}
            </AppButton>
          </div>
          <SkeletonBlock v-if="historyLoading" />
          <p
            v-else-if="!versions.length"
            class="summary"
          >
            {{ t('states.noVersions') }}
          </p>
          <div
            v-else
            class="table-wrap panel"
            tabindex="0"
            :aria-label="t('states.history')"
          >
            <table>
              <thead>
                <tr>
                  <th>{{ t('states.serial') }}</th><th>{{ t('states.published') }}</th>
                  <th>{{ t('states.bytes') }}</th><th>{{ t('states.checksum') }}</th><th>{{ t('redesign.actions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="version in versions"
                  :key="version.id"
                >
                  <td>{{ version.serial }}</td>
                  <td>{{ date(version.published_at) }}</td>
                  <td>{{ version.bytes }}</td>
                  <td><code :title="version.sha256">{{ version.sha256.slice(0, 12) }}</code></td>
                  <td>
                    <AppButton
                      v-if="canManageState && version.id !== state.current_version && !state.locked && !state.archived_at"
                      variant="secondary"
                      :disabled="pending"
                      @click="confirmation = { kind: 'restore', id: version.id }"
                    >
                      {{ t('states.restore') }}
                    </AppButton>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <template v-if="!state.archived_at">
            <h2>{{ t('states.access') }}</h2>
            <label class="field state-copy">
              {{ t('states.address') }}<input
                :value="address"
                readonly
              >
            </label>
            <form
              class="state-tools"
              @submit.prevent="perform('issue')"
            >
              <label class="field">
                {{ t('states.access') }}
                <AppSelect
                  :model-value="writable ? 'write' : 'read'"
                  :label="t('states.access')"
                  :options="[{ value: 'read', label: t('states.readOnly') }, ...(canWriteState ? [{ value: 'write', label: t('states.writable') }] : [])]"
                  @update:model-value="value => { writable = value === 'write' }"
                />
              </label>
              <label class="field">
                {{ t('states.duration') }}<input
                  v-model.number="minutes"
                  type="number"
                  min="1"
                  max="1440"
                  required
                  :disabled="pending"
                >
              </label>
              <AppButton
                type="submit"
                :disabled="pending"
              >
                {{ t('states.issue') }}
              </AppButton>
            </form>
            <div
              v-if="credential"
              class="state-copy"
            >
              <p role="status">
                {{ t('states.once') }}
              </p>
              <label class="field">{{ t('states.username') }}<input
                :value="credential.username"
                readonly
              ></label>
              <label class="field">{{ t('states.password') }}<input
                :value="credential.password"
                readonly
                autocomplete="off"
              ></label>
              <p>{{ t('states.expires') }} {{ date(credential.expires_at) }}</p>
              <AppButton
                variant="secondary"
                :disabled="pending"
                @click="perform('revoke')"
              >
                {{ t('states.revoke') }}
              </AppButton>
            </div>
          </template>
        </template>
      </template>
      <AppModal
        :open="!!confirmation"
        :title="confirmTitle"
        :description="confirmBody"
        @update:open="!$event && !pending && (confirmation = undefined)"
      >
        <div
          v-if="confirmation"
          class="state-tools"
        >
          <AppButton
            variant="secondary"
            :disabled="pending"
            @click="confirmation = undefined"
          >
            {{ t('shell.close') }}
          </AppButton>
          <AppButton
            :pending="pending"
            @click="perform(confirmation.kind)"
          >
            {{ confirmTitle }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>

<style scoped>
.state-tools { display: flex; flex-wrap: wrap; align-items: end; gap: .75rem; margin-top: 12px; }
.state-tools .field { display: grid; gap: 4px; margin: 0; min-width: 12rem; max-width: 100%; }
.state-tools .app-select { min-width: 12rem; }
.state-create { display: flex; flex-wrap: wrap; align-items: end; gap: .75rem; }
.state-tools > .btn, .state-create > .btn { margin-bottom: 1px; }
.state-copy { max-width: 36rem; margin-block: .75rem; }
.state-copy input { width: 100%; }
h2 { overflow-wrap: anywhere; }
</style>
