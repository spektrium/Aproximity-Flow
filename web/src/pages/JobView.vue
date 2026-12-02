<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { getJob, type JobDetail } from '../api/logs'
import { apiCode } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
const job = ref<JobDetail>()
const error = ref('')
let revision = 0
let timer: number | undefined

watch([() => route.params.id, () => session.user?.id], ([id, userID]) => {
  revision++
  window.clearTimeout(timer)
  job.value = undefined
  error.value = ''
  if (typeof id === 'string' && userID) void load(id, revision)
}, { immediate: true })
onUnmounted(() => { revision++; window.clearTimeout(timer) })

async function load(id: string, current: number) {
  window.clearTimeout(timer)
  try {
    const result = await getJob(id)
    if (revision !== current) return
    if (result.status === 200 && result.body?.id) {
      job.value = result.body
      error.value = ''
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
          :to="{ name: 'pipeline', params: { id: job.pipeline_id }, query: { job: job.id } }"
        >{{ t('engine.overview') }}</RouterLink>
        <header class="page-head">
          <div><h1>{{ job.name }}</h1><StatusBadge :status="job.status" /></div>
        </header>
        <div class="pipeline-panel">
          <LogPanel
            :key="job.id"
            :attempts="job.attempts"
          />
        </div>
      </template>
    </section>
  </AuthGate>
</template>
