<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import { deleteArtifact, listArtifacts, type ArtifactFile } from '../api/artifacts'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const projects = ref<Project[]>([])
const projectID = ref('')
const items = ref<ArtifactFile[]>([])
const pending = ref('')
const error = ref('')
const ready = ref(false)
const removeID = ref('')
const writable = () => {
  const project = projects.value.find((item) => item.id === projectID.value)
  return project ? canManage(project.role) || project.role === 'write' : false
}

onMounted(() => {
  void load()
})

async function load() {
  error.value = ''
  const listed = await listProjects()
  if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
    error.value = errorText(apiCode(listed.body) || 'unknown')
    ready.value = true
    return
  }
  projects.value = listed.body.items
  if (!projectID.value && projects.value[0]) projectID.value = projects.value[0].id
  await refresh()
}

async function refresh() {
  ready.value = false
  if (!projectID.value) {
    items.value = []
    ready.value = true
    return
  }
  const result = await listArtifacts(projectID.value)
  ready.value = true
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    items.value = result.body.items
    return
  }
  error.value = errorText(apiCode(result.body) || 'unknown')
}

async function remove() {
  if (pending.value || !removeID.value) return
  pending.value = 'delete'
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
    <section :aria-busy="pending !== ''">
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
      <label
        v-if="projects.length"
        class="field"
        for="artifact-project"
      >
        <span>{{ t('engine.project') }}</span>
        <select
          id="artifact-project"
          v-model="projectID"
          @change="refresh"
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
        v-else-if="items.length === 0"
        class="summary"
      >
        {{ t('artifacts.empty') }}
      </p>
      <div
        v-else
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
              <td>{{ item.expires_at }}</td>
              <td>
                <div class="row-actions">
                  <a
                    class="btn"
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
