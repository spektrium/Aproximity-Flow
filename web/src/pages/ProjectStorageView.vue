<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import ErrorState from '../components/ErrorState.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import {
  createProjectObject, deleteProjectObject, listProjectStorage, listProjectVersions, projectDownload,
  restoreProjectObject, uploadProjectObject, type ProjectObject, type ProjectVersion,
} from '../api/projectStorage'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const projects = ref<Project[]>([])
const project = ref('')
const objects = ref<ProjectObject[]>([])
const selected = ref('')
const versions = ref<ProjectVersion[]>([])
const name = ref('')
const protectedObject = ref(false)
const pending = ref(false)
const ready = ref(false)
const enabled = ref(true)
const historyLoading = ref(false)
const error = ref('')
const saved = ref(false)
const file = ref<File>()
const fileInput = ref<HTMLInputElement>()
const confirmation = ref<{ kind: 'delete' | 'restore'; version?: string }>()
let revision = 0

const activeProject = computed(() => projects.value.find(item => item.id === project.value))
const admin = computed(() => canManage(activeProject.value?.role ?? ''))
const write = computed(() => admin.value || activeProject.value?.role === 'write')
const object = computed(() => objects.value.find(item => item.id === selected.value))
const canEdit = computed(() => !!object.value && (object.value.protected ? admin.value : write.value))
const date = (timestamp: string) => new Date(timestamp).toLocaleString(locale.value)

function describe(status: number, body: unknown) {
  return status === 409 ? t('projectStorage.conflict') : errorText(apiCode(body) || 'unknown')
}

async function setup() {
  error.value = ''
  ready.value = false
  try {
    const result = await listProjects()
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = describe(result.status, result.body)
      return
    }
    projects.value = result.body.items
    project.value ||= projects.value[0]?.id ?? ''
    if (project.value) await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function refresh() {
  const response = await listProjectStorage(project.value)
  enabled.value = response.status !== 404
  if (response.status === 200) {
    objects.value = response.body.items
    if (object.value) await history()
  } else if (enabled.value) error.value = describe(response.status, response.body)
}

async function history() {
  const ticket = ++revision
  historyLoading.value = true
  versions.value = []
  try {
    const response = await listProjectVersions(project.value, selected.value)
    if (ticket !== revision) return
    if (response.status === 200) versions.value = response.body.items
    else error.value = describe(response.status, response.body)
  } catch {
    if (ticket === revision) error.value = errorText('network')
  } finally {
    if (ticket === revision) historyLoading.value = false
  }
}

function choose(id: string) {
  selected.value = id
  saved.value = false
  clearFile()
  void history()
}

function clearFile() {
  file.value = undefined
  if (fileInput.value) fileInput.value.value = ''
}

async function changeProject() {
  revision++
  ready.value = false
  selected.value = ''
  objects.value = []
  versions.value = []
  historyLoading.value = false
  saved.value = false
  protectedObject.value = false
  error.value = ''
  clearFile()
  try { await refresh() } catch { error.value = errorText('network') } finally { ready.value = true }
}

function picked(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0]
}

async function perform(action: 'create' | 'upload' | 'delete' | 'restore' | 'refresh') {
  if (pending.value) return
  const item = object.value
  pending.value = true
  saved.value = false
  error.value = ''
  try {
    if (action === 'refresh') {
      await refresh()
      return
    }
    const result = action === 'create'
      ? await createProjectObject(project.value, name.value, protectedObject.value, session.csrf)
      : item && action === 'upload' && file.value
        ? await uploadProjectObject(project.value, item, file.value, session.csrf)
        : item && action === 'restore' && confirmation.value?.version
          ? await restoreProjectObject(project.value, item, confirmation.value.version, session.csrf)
          : item && action === 'delete'
            ? await deleteProjectObject(project.value, item, session.csrf)
            : undefined
    if (!result) return
    if (result.status === 200 || result.status === 201) {
      selected.value = result.body.id
      name.value = ''
      clearFile()
      await refresh()
      saved.value = true
    } else {
      error.value = describe(result.status, result.body)
      if (result.status === 409) await refresh()
    }
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
    confirmation.value = undefined
  }
}

onMounted(() => { void setup() })
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="!ready || pending"
    >
      <header class="page-head">
        <h1>{{ t('projectStorage.title') }}</h1>
      </header>
      <SkeletonBlock v-if="!ready" />
      <ErrorState
        v-else-if="error && !project"
        :message="error"
        @retry="setup"
      />
      <p
        v-else-if="!project"
        class="summary"
      >
        {{ t('projectStorage.noProject') }}
      </p>
      <p
        v-else-if="!enabled"
        class="summary"
      >
        {{ t('projectStorage.unavailable') }}
      </p>
      <template v-else>
        <div class="storage-tools">
          <label class="field">
            {{ t('engine.project') }}
            <select
              v-model="project"
              :disabled="pending"
              @change="changeProject"
            >
              <option
                v-for="item in projects"
                :key="item.id"
                :value="item.id"
              >{{ item.name }}</option>
            </select>
          </label>
          <AppButton
            variant="secondary"
            :disabled="pending"
            @click="perform('refresh')"
          >
            {{ t('status.refresh') }}
          </AppButton>
        </div>
        <form
          v-if="write"
          class="storage-tools"
          @submit.prevent="perform('create')"
        >
          <label class="field">{{ t('projectStorage.name') }}<input
            v-model.trim="name"
            maxlength="200"
            required
            :disabled="pending"
          ></label>
          <label v-if="admin"><input
            v-model="protectedObject"
            type="checkbox"
            :disabled="pending"
          > {{ t('projectStorage.protected') }}</label>
          <AppButton
            type="submit"
            :disabled="pending"
          >
            {{ t('projectStorage.create') }}
          </AppButton>
        </form>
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
          {{ t('redesign.actionDone') }}
        </p>
        <p
          v-if="!objects.length"
          class="summary"
        >
          {{ t('projectStorage.empty') }}
        </p>
        <div
          v-else
          class="table-wrap panel"
        >
          <table>
            <thead>
              <tr><th>{{ t('projectStorage.name') }}</th><th>{{ t('projectStorage.access') }}</th><th>{{ t('projectStorage.revision') }}</th></tr>
            </thead>
            <tbody>
              <tr
                v-for="item in objects"
                :key="item.id"
              >
                <td>
                  <AppButton
                    variant="secondary"
                    :disabled="pending"
                    :pressed="selected === item.id"
                    @click="choose(item.id)"
                  >
                    {{ item.name }}
                  </AppButton>
                </td>
                <td>{{ item.deleted_at ? t('projectStorage.deleted') : t(item.protected ? 'projectStorage.protected' : 'projectStorage.shared') }}</td>
                <td>{{ item.revision }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <template v-if="object">
          <h2>{{ object.name }} · {{ t('states.history') }}</h2>
          <form
            v-if="canEdit && !object.deleted_at"
            class="storage-tools"
            @submit.prevent="perform('upload')"
          >
            <label class="field">
              {{ t('projectStorage.file') }}
              <input
                ref="fileInput"
                type="file"
                required
                :disabled="pending"
                @change="picked"
              >
            </label>
            <AppButton
              type="submit"
              :disabled="pending || !file"
            >
              {{ t('projectStorage.upload') }}
            </AppButton>
            <AppButton
              type="button"
              variant="secondary"
              :disabled="pending"
              @click="confirmation = { kind: 'delete' }"
            >
              {{ t('projectStorage.delete') }}
            </AppButton>
          </form>
          <SkeletonBlock v-if="historyLoading" />
          <p
            v-else-if="!versions.length"
            class="summary"
          >
            {{ t('projectStorage.noVersions') }}
          </p>
          <div
            v-else
            class="table-wrap panel"
            tabindex="0"
            :aria-label="t('states.history')"
          >
            <table>
              <thead>
                <tr><th>{{ t('states.published') }}</th><th>{{ t('states.bytes') }}</th><th>SHA-256</th><th>{{ t('redesign.actions') }}</th></tr>
              </thead>
              <tbody>
                <tr
                  v-for="version in versions"
                  :key="version.id"
                >
                  <td>{{ date(version.published_at) }}</td>
                  <td>{{ version.bytes }}</td>
                  <td><code :title="version.sha256">{{ version.sha256.slice(0, 12) }}</code></td>
                  <td class="storage-tools">
                    <a
                      class="btn"
                      :href="projectDownload(project, object.id, version.id)"
                    >{{ t('projectStorage.download') }}</a>
                    <AppButton
                      v-if="canEdit && object.current_version !== version.id"
                      variant="secondary"
                      :disabled="pending"
                      @click="confirmation = { kind: 'restore', version: version.id }"
                    >
                      {{ t('states.restore') }}
                    </AppButton>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </template>
      <AppModal
        :open="!!confirmation"
        :title="t(confirmation?.kind === 'restore' ? 'states.restore' : 'projectStorage.delete')"
        :description="t(confirmation?.kind === 'restore' ? 'projectStorage.restoreBody' : 'projectStorage.deleteBody')"
        @update:open="!$event && !pending && (confirmation = undefined)"
      >
        <div
          v-if="confirmation"
          class="storage-tools"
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
            {{ t(confirmation.kind === 'restore' ? 'states.restore' : 'projectStorage.delete') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>

<style scoped>
.storage-tools { display: flex; flex-wrap: wrap; align-items: end; gap: .75rem; }
.storage-tools .field { margin: 0; min-width: 0; max-width: 100%; }
.storage-tools select, .storage-tools input { max-width: 100%; }
</style>
