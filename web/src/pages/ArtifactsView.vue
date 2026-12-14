<script setup lang="ts">
import ResourceProject from '../components/ResourceProject.vue'
import { useRoute, useRouter } from 'vue-router'

import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import { deleteArtifact, listArtifacts, type ArtifactFile } from '../api/artifacts'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const route = useRoute()
const router = useRouter()
const projects = ref<Project[]>([])
const projectID = ref('')
const items = ref<ArtifactFile[]>([])
const pending = ref('')
const error = ref('')
const ready = ref(false)
const removeID = ref('')
let request = 0
const writable = () => {
  const project = projects.value.find((item) => item.id === projectID.value)
  return project ? canManage(project.role) || project.role === 'write' : false
}

onMounted(() => {
  void load()
})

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
  const current = ++request
  const id = projectID.value
  items.value = []
  ready.value = !id
  if (!id) return
  try {
    const result = await listArtifacts(id)
    if (current !== request) return
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
    } else error.value ||= errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current === request) error.value ||= errorText('network')
  } finally {
    if (current === request) ready.value = true
  }
}

async function remove() {
  if (pending.value || !removeID.value) return
  pending.value = 'delete'
  error.value = ''
  const id = removeID.value
  removeID.value = ''
  try {
    const result = await deleteArtifact(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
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
          <h1>{{ t('artifacts.title') }}</h1>
          <p class="summary">
            {{ t('artifacts.summary') }}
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
      <ResourceProject
        v-if="!route.query.project && projects.length"
        :items="projects"
      />
      <p
        v-else-if="route.query.project && ready && !projectID"
        class="alert"
        role="alert"
      >
        {{ errorText('forbidden') }}
      </p>
      <label
        v-if="projectID"
        class="field admin-filter"
        for="artifact-project"
      >
        <span>{{ t('engine.project') }}</span>
        <select
          id="artifact-project"
          v-model="projectID"
          :disabled="pending !== ''"
          @change="router.push({ query: { project: projectID } })"
        >
          <option
            v-for="project in projects"
            :key="project.id"
            :value="project.id"
          >
            {{ project.organization_name }} / {{ project.name }}
          </option>
        </select>
      </label>
      <p
        v-if="!ready"
        class="summary"
      >
        {{ t('git.loading') }}
      </p>
      <p
        v-else-if="projectID && items.length === 0 && !error"
        class="summary"
      >
        {{ t('artifacts.empty') }}
      </p>
      <div
        v-else-if="items.length"
        class="table-wrap panel"
      >
        <table>
          <thead>
            <tr>
              <th>{{ t('artifacts.path') }}</th>
              <th>{{ t('artifacts.size') }}</th>
              <th>{{ t('artifacts.checksum') }}</th>
              <th>{{ t('artifacts.expires') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="item.id"
            >
              <td>{{ item.path }}</td>
              <td>{{ item.bytes }}</td>
              <td class="mono">
                {{ item.sha256.slice(0, 12) }}
              </td>
              <td>{{ formatStamp(item.expires_at, locale) }}</td>
              <td>
                <div class="row-actions">
                  <a
                    class="btn"
                    data-variant="secondary"
                    :href="`/api/v1/artifacts/${item.id}`"
                  >{{ t('artifacts.download') }}</a>
                  <AppButton
                    v-if="writable()"
                    variant="danger"
                    @click="removeID = item.id"
                  >
                    {{ t('artifacts.remove') }}
                  </AppButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <AppModal
        :open="removeID !== ''"
        :title="t('artifacts.removeTitle')"
        :description="t('artifacts.removeBody')"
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
            :pending="pending === 'delete'"
            @click="remove"
          >
            {{ t('artifacts.remove') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
