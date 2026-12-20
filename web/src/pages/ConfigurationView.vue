<script setup lang="ts">
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'

import { computed, onMounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import {
  apiCode,
  fieldNames,
  latestPipeline,
  lintPipeline,
  savePipeline,
  type PipelineSnapshot,
} from '../api/compiler'
import { allows, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const route = useRoute()
const router = useRouter()
const projects = ref<Project[]>([])
const projectID = ref('')
const source = ref('')
const savedSource = ref('')
const validatedSource = ref('')
const loading = ref(false)
const dirty = computed(() => source.value !== savedSource.value)
const allowChange = () => !dirty.value || window.confirm(t('compiler.unsaved'))
onBeforeRouteLeave(allowChange)
onBeforeRouteUpdate((to, from) => to.query.project === from.query.project || allowChange())

function selectProject(event: Event) {
  const select = event.target as HTMLSelectElement
  const project = select.value
  select.value = projectID.value
  void router.push({ query: { project } })
}
const snapshot = ref<PipelineSnapshot | null>(null)
const pending = ref('')
const error = ref('')
const fields = ref<string[]>([])
const confirm = ref(false)
const saved = ref(false)
const writable = computed(() => {
  const project = projects.value.find((item) => item.id === projectID.value)
  return allows(project, 'pipeline.write')
})
function warningText(warning: { code: string; message: string }) {
  const key = `compiler.warnings.${warning.code}`
  const translated = t(key)
  return translated === key ? warning.message : translated
}

onMounted(() => {
  void loadProjects()
})

async function loadProjects() {
  error.value = ''
  try {
    const result = await listProjects()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      projects.value = result.body.items
      projectID.value = projects.value.find(item => item.id === route.query.project)?.id ?? ''
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

watch(projectID, () => {
  snapshot.value = null
  saved.value = false
  void loadLatest()
})

async function loadLatest() {
  const id = projectID.value
  if (!id) return
  source.value = ''
  savedSource.value = ''
  validatedSource.value = ''
  error.value = ''
  fields.value = []
  loading.value = true
  try {
    const result = await latestPipeline(id)
    if (id !== projectID.value) return
    if (result.status === 200 && typeof result.body?.source === 'string') {
      source.value = result.body.source
      savedSource.value = result.body.source
      validatedSource.value = result.body.source
      snapshot.value = result.body.snapshot
      return
    }
    if (result.status !== 404) error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (id === projectID.value) error.value = errorText('network')
  } finally {
    if (id === projectID.value) loading.value = false
  }
}

async function validate() {
  if (pending.value || loading.value || !projectID.value) return
  pending.value = 'lint'
  error.value = ''
  fields.value = []
  saved.value = false
  try {
    const result = await lintPipeline(csrf.value, projectID.value, source.value)
    if (result.status === 200 && result.body?.snapshot) {
      snapshot.value = result.body.snapshot
      validatedSource.value = source.value
      return
    }
    snapshot.value = null
    error.value = errorText(apiCode(result.body) || 'unknown')
    fields.value = fieldNames(result.body).map((name) => `${name}: ${fieldText(name)}`)
    const raw = result.body as { field_errors?: { field: string; message: string }[] } | null
    if (raw?.field_errors?.length) {
      fields.value = raw.field_errors.map((item) => `${item.field}: ${item.message}`)
    }
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function store() {
  if (pending.value || loading.value || !projectID.value || !writable.value || !snapshot.value || validatedSource.value !== source.value) return
  pending.value = 'save'
  error.value = ''
  confirm.value = false
  try {
    const result = await savePipeline(csrf.value, projectID.value, source.value)
    if (result.status === 201 && result.body?.snapshot) {
      snapshot.value = result.body.snapshot
      savedSource.value = source.value
      saved.value = true
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function jobsFor(stage: string) {
  return snapshot.value?.jobs.filter((job) => job.stage === stage) ?? []
}
</script>

<template>
  <AuthGate>
    <section
      class="compiler"
      :aria-busy="pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('compiler.title') }}</h1>
          <p class="summary">
            {{ t('compiler.summary') }}
          </p>
        </div>
      </header>
      <p
        v-if="projects.length === 0"
        class="summary"
      >
        {{ t('compiler.noProjects') }}
      </p>
      <div
        v-else
        class="split"
      >
        <form
          class="panel"
          @submit.prevent="validate"
        >
          <label
            class="field"
            for="pipeline-project"
          >
            <span>{{ t('compiler.project') }}</span>
            <select
              id="pipeline-project"
              class="app-control"
              :value="projectID"
              :disabled="pending !== ''"
              @change="selectProject"
            >
              <option
                value=""
                disabled
              >{{ t('compiler.project') }}</option>
              <option
                v-for="project in projects"
                :key="project.id"
                :value="project.id"
              >
                {{ project.organization_name }} / {{ project.name }}
              </option>
            </select>
          </label>
          <label
            class="field"
            for="pipeline-source"
          >
            <span>{{ t('compiler.source') }}</span>
            <textarea
              id="pipeline-source"
              v-model="source"
              :disabled="loading || pending !== ''"
              spellcheck="false"
            />
          </label>
          <div class="modal-actions">
            <AppButton
              type="submit"
              :pending="pending === 'lint'"
              :disabled="!projectID || loading || pending !== ''"
            >
              {{ t('compiler.validate') }}
            </AppButton>
            <AppButton
              variant="secondary"
              :disabled="!writable || !snapshot || validatedSource !== source || loading || pending !== ''"
              @click="confirm = true"
            >
              {{ t('compiler.save') }}
            </AppButton>
          </div>
          <p
            v-if="!writable"
            class="caption"
          >
            {{ t('compiler.readOnly') }}
          </p>
        </form>
        <div class="panel">
          <h2>{{ t('compiler.result') }}</h2>
          <p
            v-if="error"
            class="alert"
            role="alert"
          >
            {{ error }}
          </p>
          <ul v-if="fields.length">
            <li
              v-for="field in fields"
              :key="field"
            >
              {{ field }}
            </li>
          </ul>
          <p
            v-if="saved"
            role="status"
          >
            {{ t('compiler.saved') }}
          </p>
          <p
            v-if="!snapshot && !error"
            class="summary"
          >
            {{ t('compiler.empty') }}
          </p>
          <template v-if="snapshot">
            <p class="caption mono">
              {{ snapshot.compiler_version }} · {{ snapshot.digest.slice(0, 12) }}
            </p>
            <ul>
              <li
                v-for="warning in snapshot.warnings"
                :key="warning.code + warning.job"
              >
                {{ warning.job ? `${t('compiler.warning')} ${warning.job}` : t('compiler.warning') }}: {{ warningText(warning) }}
              </li>
            </ul>
            <div class="stage-board">
              <section
                v-for="stage in snapshot.stages"
                :key="stage"
              >
                <h3>{{ stage }}</h3>
                <article
                  v-for="job in jobsFor(stage)"
                  :key="job.name"
                  class="dag-node"
                >
                  <strong>{{ job.name }}</strong>
                  <p class="caption">
                    {{ job.needs.length ? job.needs.join(', ') : t('compiler.noNeeds') }}
                  </p>
                  <p
                    v-if="job.manual"
                    class="caption"
                  >
                    {{ job.optional ? t('compiler.optionalManual') : t('compiler.manual') }}
                  </p>
                </article>
              </section>
            </div>
          </template>
        </div>
      </div>
      <AppModal
        :open="confirm"
        :title="t('compiler.saveTitle')"
        :description="t('compiler.saveBody')"
        @update:open="confirm = $event"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirm = false"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            :pending="pending === 'save'"
            @click="store"
          >
            {{ t('compiler.save') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
