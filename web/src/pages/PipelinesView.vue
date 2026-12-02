<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import DataTable from '../components/DataTable.vue'
import { createRun, listRuns, type PipelineRun } from '../api/engine'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const projects = ref<Project[]>([])
const projectID = ref('')
const runs = ref<PipelineRun[]>([])
const pending = ref(false)
const protectedRun = ref(false)
const ready = ref(false)
const projectsReady = ref(false)
const error = ref('')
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
    projectsReady.value = true
    return
  }
  projects.value = listed.body.items
  projectsReady.value = true
  if (!projectID.value && projects.value[0]) projectID.value = projects.value[0].id
  await refresh()
}

async function refresh() {
  ready.value = false
  if (!projectID.value) {
    runs.value = []
    ready.value = true
    return
  }
  const result = await listRuns(projectID.value)
  ready.value = true
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    runs.value = result.body.items
    return
  }
  error.value = errorText(apiCode(result.body) || 'unknown')
}

async function run() {
  if (pending.value || !projectID.value) return
  pending.value = true
  error.value = ''
  try {
    const result = await createRun(csrf.value, projectID.value, protectedRun.value)
    if (result.status === 201 || result.status === 200) {
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending">
      <header class="page-head">
        <div>
          <h1>{{ t('engine.title') }}</h1>
          <p class="summary">
            {{ t('engine.summary') }}
          </p>
        </div>
        <div class="row-actions">
          <label class="check">
            <input
              v-model="protectedRun"
              type="checkbox"
              :disabled="!writable()"
            >
            <span>{{ t('engine.protectedRun') }}</span>
          </label>
          <AppButton
            :pending="pending"
            :disabled="!writable()"
            @click="run"
          >
            {{ t('engine.run') }}
          </AppButton>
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
        for="run-project"
      >
        <span>{{ t('engine.project') }}</span>
        <select
          id="run-project"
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
        v-if="projectsReady && projects.length === 0"
        class="summary"
      >
        {{ t('engine.noProjects') }}
      </p>
      <p
        v-else-if="!ready"
        class="summary"
      >
        {{ t('git.loading') }}
      </p>
      <p
        v-else-if="runs.length === 0 && !error"
        class="summary"
      >
        {{ t('engine.empty') }}
      </p>
      <DataTable
        v-else
        link-key="number"
        :columns="[
          { key: 'number', label: t('engine.number') },
          { key: 'status', label: t('engine.status') },
          { key: 'jobs', label: t('engine.jobs') },
        ]"
        :rows="runs.map((run) => ({
          id: run.id,
          href: `/pipelines/${run.id}`,
          cells: { number: String(run.number), status: run.status, jobs: String(run.jobs.length) },
        }))"
      />
    </section>
  </AuthGate>
</template>
