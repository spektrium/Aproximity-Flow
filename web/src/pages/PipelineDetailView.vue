<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import { cancelRun, getRun, playJob, retryJob, type PipelineRun } from '../api/engine'
import { apiCode } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const run = ref<PipelineRun | null>(null)
const pending = ref('')
const error = ref('')
const missing = ref(false)
const confirmCancel = ref(false)
const selected = ref('')
let timer = 0

onMounted(() => {
  void refresh()
  timer = window.setInterval(() => {
    const status = run.value?.status
    if (status === 'queued' || status === 'running' || status === 'blocked') void refresh()
  }, 2000)
})

onUnmounted(() => window.clearInterval(timer))

async function refresh() {
  error.value = ''
  missing.value = false
  const result = await getRun(String(route.params.id))
  if (result.status === 404) {
    missing.value = true
    return
  }
  if (result.status !== 200 || !result.body?.id) {
    error.value = errorText(apiCode(result.body) || 'unknown')
    return
  }
  run.value = result.body
  if (!selected.value && result.body.jobs[0]) selected.value = result.body.jobs[0].id
}

async function cancel() {
  if (pending.value || !run.value) return
  pending.value = 'cancel'
  confirmCancel.value = false
  try {
    const result = await cancelRun(csrf.value, run.value.id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function act(kind: 'retry' | 'play', id: string) {
  if (pending.value) return
  pending.value = id
  try {
    const result = kind === 'retry' ? await retryJob(csrf.value, id) : await playJob(csrf.value, id)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function jobsFor(stage: string) {
  return run.value?.jobs.filter((job) => job.stage === stage) ?? []
}

const stages = () => [...new Set(run.value?.jobs.map((job) => job.stage) ?? [])]
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== ''">
      <p
        v-if="missing"
        class="summary"
      >
        {{ t('engine.missing') }}
      </p>
      <template v-else-if="run">
        <header class="page-head">
          <div>
            <h1>{{ t('engine.runNumber', { number: run.number }) }}</h1>
            <p class="summary">
              {{ t(`engine.state.${run.status}`) }}
            </p>
          </div>
          <AppButton
            variant="danger"
            :disabled="run.status === 'succeeded' || run.status === 'failed' || run.status === 'canceled'"
            @click="confirmCancel = true"
          >
            {{ t('engine.cancel') }}
          </AppButton>
        </header>
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <p
          v-if="run.jobs.some((job) => job.status === 'queued')"
          class="caption"
        >
          {{ t('engine.waiting') }}
        </p>
        <div class="stage-board">
          <section
            v-for="stage in stages()"
            :key="stage"
          >
            <h2>{{ stage }}</h2>
            <article
              v-for="job in jobsFor(stage)"
              :key="job.id"
              class="dag-node"
              :data-selected="job.id === selected"
              @click="selected = job.id"
            >
              <strong>{{ job.name }}</strong>
              <p class="caption">
                {{ t(`engine.state.${job.status}`) }}
              </p>
              <AppButton
                v-if="job.status === 'manual'"
                :pending="pending === job.id"
                @click="act('play', job.id)"
              >
                {{ t('engine.play') }}
              </AppButton>
              <AppButton
                v-if="job.status === 'failed' || job.status === 'unknown' || job.status === 'canceled'"
                variant="secondary"
                :pending="pending === job.id"
                @click="act('retry', job.id)"
              >
                {{ t('engine.retry') }}
              </AppButton>
            </article>
          </section>
        </div>
        <LogPanel
          v-if="run.jobs.find((job) => job.id === selected)"
          :attempts="run.jobs.find((job) => job.id === selected)?.attempts ?? []"
        />
      </template>
      <AppModal
        :open="confirmCancel"
        :title="t('engine.cancelTitle')"
        :description="t('engine.cancelBody')"
        @update:open="confirmCancel = $event"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmCancel = false"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending === 'cancel'"
            @click="cancel"
          >
            {{ t('engine.cancel') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
