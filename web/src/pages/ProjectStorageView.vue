<script setup lang="ts">
import Breadcrumbs from '../components/Breadcrumbs.vue'
import ResourceProject from '../components/ResourceProject.vue'
import { useResourceForm } from '../composables/resourceForm'
import { useRoute } from 'vue-router'

import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
import AppIcon from '../components/AppIcon.vue'
import EmptyState from '../components/EmptyState.vue'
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
const route = useRoute()
const projects = ref<Project[]>([])
const project = ref('')
const objects = ref<ProjectObject[]>([])
const selected = ref('')
const versions = ref<ProjectVersion[]>([])
const name = ref('')
const ru = computed(() => locale.value === 'ru')
const summary = computed(() => ru.value ? 'Храните файлы между запусками. В отличие от артефакта задачи, объект доступен по имени и имеет историю версий.' : 'Reuse files across runs. Unlike a job artifact, a project object has a stable name and a version history.')
const drawer = ref(false)
const search = ref('')
const sort = ref('name')
const visible = computed(() => objects.value.filter(item => item.name.toLowerCase().includes(search.value.trim().toLowerCase())).sort((a,b) =>
  sort.value === 'name' ? a.name.localeCompare(b.name) : b.revision - a.revision))
const dirty = () => Boolean(name.value || protectedObject.value)
useResourceForm(drawer, dirty, closeForm)
function closeForm() {
  if (pending.value || (dirty() && !window.confirm(t('compiler.unsaved')))) return
  drawer.value = false
  name.value = error.value = ''
  protectedObject.value = false
}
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
    project.value ||= projects.value.find(item => item.id === route.query.project)?.id ?? ''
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
      drawer.value = false
      protectedObject.value = false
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
      class="admin-page resource-page"
      :aria-busy="!ready || pending"
    >
      <Breadcrumbs
        v-if="activeProject"
        :items="[{label: t('nav.projects'), to: '/projects'}, {label: activeProject.name, to: '/projects/' + activeProject.id + '/settings'}, {label: t('projectStorage.title')}]"
      />
      <header class="page-head">
        <div>
          <h1>{{ t('projectStorage.title') }}</h1><p class="summary">
            {{ summary }}
          </p>
        </div>
        <AppButton
          v-if="write && enabled && objects.length"
          :disabled="pending"
          @click="drawer=true"
        >
          <AppIcon name="plus" />{{ t('projectStorage.create') }}
        </AppButton>
      </header>
      <SkeletonBlock v-if="!ready" />
      <ErrorState
        v-else-if="error && !project"
        :message="error"
        @retry="setup"
      />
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
        {{ t('projectStorage.noProject') }}
      </p>
      <p
        v-else-if="!enabled"
        class="summary"
      >
        {{ t('projectStorage.unavailable') }}
      </p>
      <template v-else>
        <div
          v-if="objects.length || error"
          class="resource-tools"
        >
          <template v-if="objects.length">
            <input
              v-model="search"
              class="app-control"
              type="search"
              :aria-label="t('projectStorage.name')"
              :placeholder="t('projectStorage.name')"
            >
            <select
              v-model="sort"
              class="app-control"
              :aria-label="ru ? 'Сортировка' : 'Sort by'"
            >
              <option value="name">
                {{ t('projectStorage.name') }} ↑
              </option><option value="revision">
                {{ t('projectStorage.revision') }} ↓
              </option>
            </select>
          </template>
          <AppButton
            variant="secondary"
            :disabled="pending"
            @click="perform('refresh')"
          >
            <AppIcon name="refresh" />{{ t('status.refresh') }}
          </AppButton>
        </div>
        <AppDrawer
          :open="drawer"
          :title="t('projectStorage.create')"
          :description="activeProject?.name"
          :close-disabled="pending"
          @update:open="closeForm"
        >
          <form
            class="resource-form"
            @submit.prevent="perform('create')"
          >
            <p>{{ summary }}</p>
            <label>{{ t('projectStorage.name') }}<input
              v-model.trim="name"
              class="app-control"
              maxlength="200"
              required
              pattern="[a-zA-Z0-9][a-zA-Z0-9._\-]{0,62}(/[a-zA-Z0-9][a-zA-Z0-9._\-]{0,62})*"
              placeholder="infra/inventory"
            ></label>
            <small>{{ ru ? 'До 200 символов. Разделяйте части имени знаком /. Каждая часть начинается с буквы или цифры, до 63 символов (A–Z, a–z, 0–9, точка, дефис и подчёркивание).' : 'Up to 200 characters. Separate parts with /. Start each part with a letter or number, up to 63 characters (A–Z, a–z, 0–9, dot, hyphen and underscore).' }}</small>
            <label
              v-if="admin"
              class="resource-check"
            ><input
              v-model="protectedObject"
              type="checkbox"
            >{{ t('projectStorage.protected') }}</label>
            <small v-if="admin">{{ ru ? 'Защищённые объекты доступны в интерфейсе только администраторам и владельцам.' : 'Only administrators and owners can access protected objects in the UI.' }}</small>
            <p>{{ ru ? 'Загрузите первую версию после создания. В YAML задачи укажите имя в storage.consume для чтения или storage.publish для публикации новой версии.' : 'Upload the first version after creation. Reference this name in the job YAML under storage.consume to read it or storage.publish to publish a new version.' }}</p>
            <p
              v-if="error"
              class="alert"
              role="alert"
            >
              {{ error }}
            </p>
            <div class="modal-actions">
              <AppButton
                variant="secondary"
                :disabled="pending"
                @click="closeForm"
              >
                {{ t('identity.cancel') }}
              </AppButton><AppButton
                type="submit"
                :pending="pending"
              >
                {{ t('projectStorage.create') }}
              </AppButton>
            </div>
          </form>
        </AppDrawer>
        <p
          v-if="error && !drawer"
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
        <EmptyState
          v-if="!objects.length && (!error || drawer)"
          class="resource-empty"
          :title="t('projectStorage.empty')"
          :body="ru ? 'Создайте объект, затем загрузите файл или опубликуйте версию из задачи.' : 'Create an object, then upload a file or publish a version from a job.'"
        >
          <template #icon>
            <AppIcon
              name="database"
              :size="32"
            />
          </template>
          <AppButton
            v-if="write"
            @click="drawer=true"
          >
            <AppIcon name="plus" />{{ t('projectStorage.create') }}
          </AppButton>
        </EmptyState>
        <p v-if="objects.length && !visible.length">
          {{ t('redesign.noFiltered') }}
        </p>
        <div
          v-if="visible.length"
          class="table-wrap panel"
        >
          <table class="runner-table">
            <thead>
              <tr><th>{{ t('projectStorage.name') }}</th><th>{{ t('projectStorage.access') }}</th><th>{{ t('projectStorage.revision') }}</th><th>{{ ru ? 'Текущая версия' : 'Current version' }}</th><th>{{ ru ? 'Версии' : 'Versions' }}</th><th>{{ t('states.bytes') }}</th><th>{{ t('states.published') }}</th></tr>
            </thead>
            <tbody>
              <tr
                v-for="item in visible"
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
                <td :data-label="t('projectStorage.access')">
                  {{ item.deleted_at ? t('projectStorage.deleted') : t(item.protected ? 'projectStorage.protected' : 'projectStorage.shared') }}
                </td>
                <td :data-label="t('projectStorage.revision')">
                  {{ item.revision }}
                </td><td :data-label="ru ? 'Текущая версия' : 'Current version'">
                  <code :title="item.current_version">{{ item.current_version?.slice(0,8) || '—' }}</code>
                </td><td :data-label="ru ? 'Версии' : 'Versions'">
                  {{ item.version_count }}
                </td><td :data-label="t('states.bytes')">
                  {{ item.current_bytes ?? '—' }}
                </td><td :data-label="t('states.published')">
                  {{ item.published_at ? date(item.published_at) : '—' }}
                </td>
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
            v-else-if="!versions.length && !error"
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
            <table class="runner-table">
              <thead>
                <tr><th>{{ t('states.published') }}</th><th>{{ t('states.bytes') }}</th><th>SHA-256</th><th>{{ t('redesign.actions') }}</th></tr>
              </thead>
              <tbody>
                <tr
                  v-for="version in versions"
                  :key="version.id"
                >
                  <td :data-label="t('states.published')">
                    {{ date(version.published_at) }} <strong v-if="object.current_version === version.id">{{ ru ? 'Текущая' : 'Current' }}</strong>
                  </td>
                  <td :data-label="t('states.bytes')">
                    {{ version.bytes }}
                  </td>
                  <td data-label="SHA-256">
                    <code :title="version.sha256">{{ version.sha256.slice(0, 12) }}</code>
                  </td>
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
            :variant="confirmation.kind === 'delete' ? 'danger' : 'primary'"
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
