<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { listPrivateJobData, type PrivateJobData } from '../api/artifacts'
import { getJob, type JobDetail } from '../api/logs'
import { shellProject } from '../composables/shell'
import { apiCode, getProject } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const contextProject = inject(shellProject)
const route = useRoute()
const router = useRouter()
const attemptID = computed({
  get: () => typeof route.query.attempt === 'string' ? route.query.attempt : '',
  set: (attempt: string) => {
    void router.replace({ query: { ...route.query, attempt: attempt || undefined } })
  },
})
const session = useSessionStore()
const job = ref<JobDetail>()
const attempt = computed(() => job.value?.attempts.find(item => item.id === attemptID.value) ?? job.value?.attempts.at(-1))
const error = ref('')
const privateData = ref<PrivateJobData[]>([])
const privateError = ref('')
const selectedPrivateData = computed(() => privateData.value.filter(item => item.attempt_id === attempt.value?.id))
let revision = 0
let timer: number | undefined

watch([() => route.params.id, () => session.user?.id], ([id, userID]) => {
  revision++
  window.clearTimeout(timer)
  job.value = undefined
  error.value = ''
  privateData.value = []
  privateError.value = ''
  if (typeof id === 'string' && userID) void load(id, revision)
}, { immediate: true })
onUnmounted(() => { if (contextProject) contextProject.value = undefined; revision++; window.clearTimeout(timer) })

async function load(id: string, current: number) {
  window.clearTimeout(timer)
  try {
    const result = await getJob(id)
    if (revision !== current) return
    if (result.status === 200 && result.body?.id) {
      if (route.query.project && route.query.project !== result.body.project_id) { job.value = undefined; error.value = t("logs.missing"); return }
      job.value = result.body
      if (contextProject && result.body.project_id && contextProject.value?.id !== result.body.project_id) {
        const requested = result.body.project_id
        contextProject.value = undefined
        const details = await getProject(requested)
        if (revision !== current) return
        if (details.status === 200 && details.body.project.id === requested) contextProject.value = details.body.project
      }
      error.value = ''
      await loadPrivate(id, current)
    } else {
      if (result.status === 404 || result.status === 403 || result.status === 401) job.value = undefined
      error.value = result.status === 404 ? t('logs.missing') : errorText(apiCode(result.body) || 'unknown')
    }
  } catch {
    if (revision === current) error.value = errorText('network')
  } finally {
    if (revision === current && ['queued', 'leased', 'running', 'pending', 'manual'].includes(job.value?.status ?? '')) {
      timer = window.setTimeout(() => { void load(id, current) }, 2000)
    }
  }
}
async function loadPrivate(id: string, current: number) {
  try {
    const result = await listPrivateJobData(id)
    if (revision !== current) return
    if (result.status === 200) {
      privateData.value = result.body.items
      privateError.value = ''
    } else {
      privateData.value = []
      privateError.value = [403, 404].includes(result.status) ? '' : errorText(apiCode(result.body) || 'unknown')
    }
  } catch {
    if (revision === current) privateError.value = errorText('network')
  }
}
</script>

<template>
  <AuthGate>
    <section>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <SkeletonBlock v-if="!job && !error" />
      <template v-if="job">
        <RouterLink
          class="back"
          :to="{ name: 'pipeline', params: { id: job.pipeline_id }, query: { job: job.id, from: route.query.from } }"
        >{{ t('engine.overview') }}</RouterLink>
        <header class="page-head">
          <div><h1>{{ job.name }}</h1><StatusBadge :status="attempt?.status ?? job.status" /></div>
        </header>
        <div class="pipeline-panel">
          <LogPanel
            :key="job.id"
            v-model:attempt-id="attemptID"
            :job-name="job.name"
            :attempts="job.attempts"
          />
        </div>
        <section
          v-if="selectedPrivateData.length || privateError"
          class="pipeline-panel"
        >
          <h2>{{ t('privateData.title') }}</h2>
          <p
            v-if="privateError"
            role="alert"
          >
            {{ privateError }}
          </p>
          <div
            v-else
            class="table-wrap"
          >
            <table>
              <thead>
                <tr>
                  <th>{{ t('privateData.name') }}</th>
                  <th>{{ t('privateData.bytes') }}</th>
                  <th>SHA-256</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in selectedPrivateData"
                  :key="item.id"
                >
                  <td>{{ item.name }}</td>
                  <td>{{ item.bytes }}</td>
                  <td><code :title="item.sha256">{{ item.sha256.slice(0, 12) }}</code></td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </section>
  </AuthGate>
</template>
