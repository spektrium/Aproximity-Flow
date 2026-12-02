<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import AppButton from '../../components/AppButton.vue'
import AppDrawer from '../../components/AppDrawer.vue'
import AppModal from '../../components/AppModal.vue'
import Breadcrumbs from '../../components/Breadcrumbs.vue'
import DataTable from '../../components/DataTable.vue'
import EmptyState from '../../components/EmptyState.vue'
import FeatureGate from '../../components/FeatureGate.vue'
import ScreenState from '../../components/ScreenState.vue'
import StatusBadge from '../../components/StatusBadge.vue'
import { useToasts } from '../../stores/toasts'
import { can, type Job } from '../actions'
import { activity } from '../fixtures'
import { usePreviewStore } from '../store'
import { useExampleView } from '../view'

const route = useRoute()
const { t } = useI18n()
const store = usePreviewStore()
const toasts = useToasts()
const { run, role, pending, selectedJobId } = storeToRefs(store)
const { view, pending: viewPending, clearView } = useExampleView()
const tab = ref('overview')
const cancelOpen = ref(false)
const activityOpen = ref(false)

const positions: Record<string, { x: number; y: number }> = {
  lint: { x: 16, y: 72 },
  test: { x: 210, y: 24 },
  publish: { x: 404, y: 24 },
  notify: { x: 210, y: 112 },
}

const known = computed(() => route.params.id === String(run.value.number))
const selected = computed(() => run.value.jobs.find((job) => job.id === selectedJobId.value) ?? run.value.jobs[0])
const crumbs = computed(() => [
  { label: t('preview.screens.pipelines'), to: '/pipelines' },
  { label: `#${run.value.number}` },
])
const edges = computed(() => run.value.jobs.flatMap((job) => job.dependsOn.flatMap((dependency) => {
  const from = positions[dependency]
  const to = positions[job.id]
  if (!from || !to) return []
  return [{ id: `${dependency}-${job.id}`, x1: from.x + 140, y1: from.y + 18, x2: to.x, y2: to.y + 18 }]
})))
const jobRows = computed(() => run.value.jobs.map((job) => ({
  id: job.id,
  href: `/jobs/${job.id}`,
  cells: { name: job.name, status: job.status, duration: job.duration, agent: job.agent },
})))
const jobColumns = computed(() => [
  { key: 'name', label: t('preview.columns.name') },
  { key: 'status', label: t('preview.columns.status') },
  { key: 'duration', label: t('preview.meta.duration') },
  { key: 'agent', label: t('preview.screens.runner') },
])

const retryReason = computed(() => (
  run.value.status === 'failure' || run.value.status === 'canceled' ? '' : t('preview.reasons.notFailed')
))
const cancelReason = computed(() => (
  run.value.status === 'running' || run.value.status === 'pending' ? '' : t('preview.reasons.notRunning')
))
const manualReason = computed(() => {
  const job = selected.value
  if (!job?.manual) return t('preview.reasons.notManual')
  if (job.status === 'running' || job.status === 'success') return t('preview.reasons.alreadyDone')
  const waiting = job.dependsOn.some((id) => run.value.jobs.find((item) => item.id === id)?.status !== 'success')
  return waiting ? t('preview.reasons.waiting') : ''
})

function selectJob(id: string) {
  selectedJobId.value = id
}

function onDagKey(event: KeyboardEvent) {
  const ids = run.value.jobs.map((job) => job.id)
  const index = ids.indexOf(selected.value?.id ?? ids[0] ?? '')
  if (event.key !== 'ArrowRight' && event.key !== 'ArrowDown' && event.key !== 'ArrowLeft' && event.key !== 'ArrowUp') return
  event.preventDefault()
  const next = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? Math.min(ids.length - 1, index + 1) : Math.max(0, index - 1)
  const id = ids[next]
  if (id) selectedJobId.value = id
}

async function finish(code: string, successKey: string) {
  if (code === 'busy') return
  if (code === 'ok') toasts.push('success', t(successKey))
  else toasts.push('error', t(`preview.errors.${code}`))
}

async function onRetry() {
  await finish(await store.retry(), 'preview.toast.queued')
}

async function onCancel() {
  const code = await store.cancel()
  if (code !== 'busy') cancelOpen.value = false
  await finish(code, 'preview.toast.canceled')
}

async function onManual() {
  await finish(await store.manual(), 'preview.toast.queued')
}

function jobLabel(job: Job) {
  return `${job.name} ${t(`preview.jobStatus.${job.status}`)}`
}
</script>

<template>
  <Breadcrumbs :items="crumbs" />
  <EmptyState v-if="!known" />
  <ScreenState
    v-else
    :view="view"
    :pending="viewPending"
    @retry="clearView"
  >
    <header class="title-row">
      <div>
        <p class="caption">
          <StatusBadge :status="run.status" />
          <span class="mono">#{{ run.number }}</span>
        </p>
        <h1>{{ run.title }}</h1>
      </div>
      <div class="action-row">
        <AppButton
          variant="secondary"
          @click="activityOpen = true"
        >
          {{ t('preview.actions.activity') }}
        </AppButton>
        <FeatureGate :allowed="can(role, 'pipelines:write')">
          <AppButton
            variant="secondary"
            :disabled="Boolean(retryReason)"
            :pending="pending === 'retry'"
            :aria-describedby="retryReason ? 'retry-reason' : undefined"
            @click="onRetry"
          >
            {{ t('preview.actions.retry') }}
          </AppButton>
        </FeatureGate>
        <FeatureGate :allowed="can(role, 'pipelines:cancel')">
          <AppButton
            variant="danger"
            :disabled="Boolean(cancelReason) || pending === 'cancel'"
            :aria-describedby="cancelReason ? 'cancel-reason' : undefined"
            @click="cancelOpen = true"
          >
            {{ t('preview.actions.cancel') }}
          </AppButton>
        </FeatureGate>
        <FeatureGate :allowed="can(role, 'pipelines:write')">
          <AppButton
            :disabled="Boolean(manualReason)"
            :pending="pending === 'manual'"
            :aria-describedby="manualReason ? 'manual-reason' : undefined"
            @click="onManual"
          >
            {{ t('preview.actions.runManual') }}
          </AppButton>
        </FeatureGate>
      </div>
    </header>
    <p
      v-if="retryReason"
      id="retry-reason"
      class="caption"
    >
      {{ retryReason }}
    </p>
    <p
      v-if="cancelReason"
      id="cancel-reason"
      class="caption"
    >
      {{ cancelReason }}
    </p>
    <p
      v-if="manualReason"
      id="manual-reason"
      class="caption"
    >
      {{ manualReason }}
    </p>
    <dl class="meta-row">
      <div><dt>{{ t('preview.meta.branch') }}</dt><dd>{{ run.branch }}</dd></div>
      <div>
        <dt>{{ t('preview.meta.commit') }}</dt><dd class="mono">
          {{ run.sha }}
        </dd>
      </div>
      <div><dt>{{ t('preview.meta.author') }}</dt><dd>{{ run.author }}</dd></div>
      <div><dt>{{ t('preview.meta.trigger') }}</dt><dd>{{ run.trigger }}</dd></div>
      <div><dt>{{ t('preview.meta.duration') }}</dt><dd>{{ run.duration }}</dd></div>
    </dl>
    <TabsRoot
      v-model="tab"
      class="pipeline-tabs"
    >
      <TabsList
        class="tabs-list"
        :aria-label="t('preview.screens.pipeline')"
      >
        <TabsTrigger value="overview">
          {{ t('preview.tabs.overview') }}
        </TabsTrigger>
        <TabsTrigger value="jobs">
          {{ t('preview.tabs.jobs') }}
        </TabsTrigger>
        <TabsTrigger value="logs">
          {{ t('preview.tabs.logs') }}
        </TabsTrigger>
        <TabsTrigger value="artifacts">
          {{ t('preview.tabs.artifacts') }}
        </TabsTrigger>
      </TabsList>
      <TabsContent value="overview">
        <div
          class="dag"
          role="listbox"
          :aria-label="t('preview.dag')"
          @keydown="onDagKey"
        >
          <div class="dag-canvas">
            <svg
              class="dag-edges"
              aria-hidden="true"
            >
              <line
                v-for="edge in edges"
                :key="edge.id"
                :x1="edge.x1"
                :y1="edge.y1"
                :x2="edge.x2"
                :y2="edge.y2"
                stroke="currentColor"
              />
            </svg>
            <button
              v-for="job in run.jobs"
              :key="job.id"
              type="button"
              class="dag-node"
              role="option"
              :aria-selected="job.id === selected?.id"
              :style="{ left: `${positions[job.id]?.x ?? 0}px`, top: `${positions[job.id]?.y ?? 0}px` }"
              @click="selectJob(job.id)"
            >
              {{ jobLabel(job) }}
            </button>
          </div>
        </div>
        <div class="split">
          <DataTable
            :columns="jobColumns"
            :rows="jobRows"
            link-key="name"
          />
          <section :aria-label="t('preview.log')">
            <h2>{{ selected?.name }}</h2>
            <pre class="log-view">{{ selected?.log || t('preview.logEmpty') }}</pre>
          </section>
        </div>
      </TabsContent>
      <TabsContent value="jobs">
        <DataTable
          :columns="jobColumns"
          :rows="jobRows"
          link-key="name"
        />
      </TabsContent>
      <TabsContent value="logs">
        <pre class="log-view">{{ selected?.log || t('preview.logEmpty') }}</pre>
      </TabsContent>
      <TabsContent value="artifacts">
        <p class="summary">
          {{ t('preview.artifactsLater') }}
        </p>
      </TabsContent>
    </TabsRoot>
  </ScreenState>
  <AppModal
    :open="cancelOpen"
    :title="t('preview.cancelTitle')"
    :description="t('preview.cancelBody')"
    @update:open="cancelOpen = $event"
  >
    <div class="modal-actions">
      <AppButton
        variant="secondary"
        @click="cancelOpen = false"
      >
        {{ t('preview.actions.keepRunning') }}
      </AppButton>
      <AppButton
        variant="danger"
        :pending="pending === 'cancel'"
        @click="onCancel"
      >
        {{ t('preview.actions.confirmCancel') }}
      </AppButton>
    </div>
  </AppModal>
  <AppDrawer
    :open="activityOpen"
    :title="t('preview.activityTitle')"
    @update:open="activityOpen = $event"
  >
    <ul>
      <li
        v-for="item in activity"
        :key="item.id"
      >
        <span class="mono">{{ item.time }}</span> {{ item.text }}
      </li>
    </ul>
  </AppDrawer>
</template>
