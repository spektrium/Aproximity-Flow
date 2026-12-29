<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import type { JobRun } from '../api/engine'
import { listArtifacts, type ArtifactFile } from '../api/artifacts'
import { jobContext, type JobContext } from '../api/deployments'
import { formatDuration, formatStamp, runningDuration } from '../composables/runTime'
import ApprovalPanel from './ApprovalPanel.vue'
import AppButton from './AppButton.vue'
import AppIcon from './AppIcon.vue'
import AppSelect from './AppSelect.vue'
import LogPanel from './LogPanel.vue'
import SkeletonBlock from './SkeletonBlock.vue'
import StatusBadge from './StatusBadge.vue'

const props = defineProps<{ focusLogs?: boolean; job: JobRun; projectId: string; writable: boolean; playOnly?: boolean; retryOnly?: boolean; pending: boolean; now: number }>()
const emit = defineEmits<{ reconcile: [id: string, status: string]; play: [id: string]; retry: [id: string] }>()
const { t, te, locale } = useI18n()
const waitingLabel = computed(() => {
  const reasons = props.job.queue_reasons?.length ? props.job.queue_reasons : props.job.queue_reason ? [props.job.queue_reason] : []
  return reasons.map((reason) => {
    const key = `runners.waiting.${reason}`
    return te(key) ? t(key) : reason
  }).join(' · ')
})
const approvalJob = computed(() => ['awaiting_approval', 'approval_expired', 'approval_rejected'].includes(props.job.status))
const tab = ref(approvalJob.value && !props.focusLogs ? 'approval' : 'logs')
watch(() => props.focusLogs, focus => { if (focus) tab.value = 'logs' })
const attemptID = ref('')
const attempt = computed(() => props.job.attempts.find(item => item.id === attemptID.value) ?? props.job.attempts.at(-1))
const attemptOptions = computed(() => props.job.attempts.map(item => ({
  value: item.id,
  label: `#${item.number} · ${t(`engine.state.${item.status}`)}`,
})))
const duration = computed(() => formatDuration(runningDuration(attempt.value?.created_at, attempt.value?.finished_at, attempt.value?.status === 'running', props.now), locale.value))
const files = ref<ArtifactFile[]>([])
const loading = ref(false)
const failed = ref(false)
const context = ref<JobContext | null>(null)
const contextError = ref('')

let poll: number | undefined
let contextGeneration = 0
let contextAbort: AbortController | undefined
let contextInflight = false
const contextStale = ref(false)
async function loadContext(id: string, reset = false) {
  if (reset) {
    context.value = null
    contextError.value = ''
    contextStale.value = false
  }
  if (contextInflight && !reset) return
  contextAbort?.abort()
  contextAbort = new AbortController()
  const current = ++contextGeneration
  const signal = contextAbort.signal
  contextInflight = true
  try {
    const result = await jobContext(id, signal)
    if (current !== contextGeneration || id !== props.job.id) return
    if (result.status === 200) {
      const previous = context.value?.approval
      const next = result.body.approval
      context.value = result.body
      if (props.job.status === 'awaiting_approval' && next && (
        (next.status !== 'pending' && previous?.status !== next.status) ||
        (previous && (previous.can_approve !== next.can_approve || previous.can_reject !== next.can_reject || previous.received_count !== next.received_count))
      )) emit('reconcile', id, next.status)
      contextError.value = ''
      contextStale.value = false
      return
    }
    if (result.status === 403 || result.status === 404) context.value = null
    contextError.value = t(result.status === 403 ? 'identity.errors.forbidden' : result.status === 404 ? 'ux05.approvalMissing' : 'identity.errors.unknown')
    contextStale.value = Boolean(context.value)
  } catch {
    if (current !== contextGeneration || id !== props.job.id || signal.aborted) return
    contextError.value = t('errors.network')
    contextStale.value = Boolean(context.value)
  } finally {
    if (current === contextGeneration) contextInflight = false
  }
}
function onDecided(keepError = false) {
  if (!keepError) contextError.value = ''
  // Fence any context request started before the decision.
  contextInflight = false
  contextStale.value = true
  void loadContext(props.job.id, !keepError)
}
function stopPoll() {
  if (poll) window.clearInterval(poll)
  poll = undefined
}
function startPoll(id: string) {
  stopPoll()
  if (props.job.status !== 'awaiting_approval') return
  poll = window.setInterval(() => { void loadContext(id) }, 2500)
}

watch([() => props.job.id, () => props.job.status, () => props.job.attempts.length], ([id], [previous]) => {
  if (id !== previous) tab.value = approvalJob.value && !props.focusLogs ? 'approval' : 'logs'
  void loadContext(id, true)
  startPoll(id)
}, { immediate: true })
onUnmounted(() => {
  contextGeneration++
  contextAbort?.abort()
  stopPoll()
})

watch(() => props.job.attempts, (attempts, previous) => {
  const following = !attemptID.value || attemptID.value === previous?.at(-1)?.id
  if (following || !attempts.some(item => item.id === attemptID.value)) attemptID.value = attempts.at(-1)?.id ?? ''
}, { immediate: true })
watch([tab, () => attempt.value?.id, () => props.projectId, () => attempt.value?.status], async ([active, id, project], _, onCleanup) => {
  if (active !== 'artifacts') return
  files.value = []
  failed.value = false
  loading.value = false
  if (!id) return
  let current = true
  onCleanup(() => { current = false })
  loading.value = true
  try {
    const response = await listArtifacts(project)
    if (!current) return
    if (response.status === 200) files.value = response.body.items.filter(file => file.attempt_id === id)
    else failed.value = true
  } catch {
    if (current) failed.value = true
  } finally {
    if (current) loading.value = false
  }
})
</script>

<template>
  <section class="pipeline-panel job-inspector">
    <header class="inspector-heading">
      <div class="inspector-identity">
        <div class="inspector-title">
          <h2 :title="job.display_name || job.name">
            {{ job.display_name || job.name }}
          </h2>
          <p
            v-if="job.logical_name"
            class="caption"
          >
            {{ job.logical_name }}<template v-if="job.instance_key">
              / {{ job.instance_key }}
            </template>
          </p>
        </div>
        <StatusBadge :status="job.status" />
        <span
          v-if="attempt && (attempt.id !== job.attempts.at(-1)?.id || attempt.status !== job.status)"
          class="inspector-attempt caption"
        >
          {{ t('ux05.history') }} #{{ attempt.number }}
          <StatusBadge :status="attempt.status" />
        </span>
      </div>
      <p
        v-if="waitingLabel && !approvalJob"
        class="caption"
      >
        {{ t('runners.waitingReason') }}: {{ waitingLabel }}
      </p>
      <span class="inspector-duration caption"><AppIcon
        name="clock"
        :size="13"
      />{{ duration }}</span>
      <span
        v-if="attempt?.runner"
        class="inspector-runner caption"
        :title="attempt.runner"
      ><AppIcon
        name="runners"
        :size="13"
      /><span>{{ attempt.runner }}</span></span>
      <label
        v-if="job.attempts.length"
        class="attempt-control"
      >
        <span>{{ t('logs.attempt') }}</span>
        <AppSelect
          v-model="attemptID"
          :label="t('logs.attempt')"
          :options="attemptOptions"
          live-label
        />
      </label>
      <div class="inspector-actions">
        <AppButton
          v-if="(writable || playOnly) && job.status === 'manual'"
          size="sm"
          :disabled="pending || Boolean(job.play_blocked)"
          :title="job.play_blocked ? t(`polish.playBlocked.${job.play_blocked}`) : t('engine.play')"
          @click="emit('play', job.id)"
        >
          {{ job.play_blocked ? t(`polish.playBlocked.${job.play_blocked}`) : t('engine.play') }}
        </AppButton>
        <AppButton
          v-if="(writable || retryOnly) && ['failed', 'unknown', 'canceled', 'approval_rejected', 'approval_expired'].includes(job.status)"
          size="sm"
          variant="secondary"
          :disabled="pending"
          @click="emit('retry', job.id)"
        >
          {{ t('engine.retry') }}
        </AppButton>
        <RouterLink
          class="icon-button"
          data-size="sm"
          :to="{ name: 'job', params: { id: job.id }, query: { attempt: attempt?.id, project: projectId } }"
          :aria-label="t('redesign.openJob')"
          :title="t('redesign.openJob')"
        ><AppIcon
          name="external"
          :size="15"
        /></RouterLink>
      </div>
    </header>
    <TabsRoot
      v-model="tab"
      class="inspector-tabs"
    >
      <TabsList
        class="tabs-list"
        :aria-label="t('polish.jobInspector')"
      >
        <TabsTrigger
          v-if="context?.approval || approvalJob"
          value="approval"
        >
          {{ t('ux05.approvalTab') }}
        </TabsTrigger>
        <TabsTrigger value="logs">
          {{ t('engine.logs') }}
        </TabsTrigger>
        <TabsTrigger value="steps">
          {{ t('polish.steps') }}
        </TabsTrigger>
        <TabsTrigger value="details">
          {{ t('polish.details') }}
        </TabsTrigger>
        <TabsTrigger value="artifacts">
          {{ t('engine.artifacts') }}
        </TabsTrigger>
      </TabsList>
      <TabsContent
        value="approval"
        class="inspector-content"
      >
        <p
          v-if="contextError"
          class="alert"
          role="alert"
        >
          {{ contextError }}{{ contextStale ? ` · ${t('ux05.staleData')}` : '' }}
        </p>
        <ApprovalPanel
          v-if="context?.approval"
          :item="context.approval"
          :project-id="projectId"
          :disabled="contextStale || (context.approval.status === 'pending' && job.status !== 'awaiting_approval')"
          @decided="onDecided"
          @failed="(message: string) => { contextError = message }"
        />
        <p
          v-else-if="!contextError"
          class="caption"
        >
          {{ t('engine.state.' + job.status) }}
        </p>
      </TabsContent>
      <TabsContent
        v-show="tab === 'logs'"
        force-mount
        value="logs"
        class="inspector-logs"
      >
        <LogPanel
          v-model:attempt-id="attemptID"
          :attempts="job.attempts"
          :job-name="job.name"
          :show-attempt-selector="false"
        />
      </TabsContent>
      <TabsContent
        value="steps"
        class="inspector-content"
      >
        <p
          v-if="!job.steps?.length"
          class="caption"
        >
          {{ t('polish.noSteps') }}
        </p>
        <template v-else>
          <ol class="inspector-steps">
            <li
              v-for="(step, index) in job.steps"
              :key="index"
            >
              <span class="step-index">{{ index + 1 }}</span>{{ step || t('polish.stepNumber', { number: index + 1 }) }}
            </li>
          </ol>
          <p class="caption">
            {{ t('polish.stepTimingUnavailable') }}
          </p>
        </template>
      </TabsContent>
      <TabsContent
        value="details"
        class="inspector-content"
      >
        <dl class="inspector-facts">
          <div v-if="job.group">
            <dt>{{ t('polish.jobGroup') }}</dt><dd>{{ job.group }}</dd>
          </div>
          <div v-if="job.logical_name">
            <dt>{{ t('polish.logicalJob') }}</dt><dd>{{ job.logical_name }}</dd>
          </div>
          <div v-if="job.instance_key">
            <dt>{{ t('polish.instance') }}</dt><dd>{{ job.instance_key }}</dd>
          </div>
          <div v-if="job.matrix && Object.keys(job.matrix).length">
            <dt>{{ t('polish.matrixParameters') }}</dt>
            <dd>{{ Object.entries(job.matrix).map(([key, value]) => key + '=' + value).join(', ') }}</dd>
          </div>
          <div v-if="job.environment">
            <dt>{{ t('polish.planEnvironment') }}</dt><dd>{{ job.environment }}</dd>
          </div>
          <div><dt>{{ t('engine.stage') }}</dt><dd>{{ job.stage }}</dd></div>
          <div><dt>{{ t('engine.needs') }}</dt><dd>{{ job.needs.join(', ') || '—' }}</dd></div>
          <div v-if="job.path_filter_reason">
            <dt>{{ t('engine.pathFilters.label') }}</dt><dd>{{ t(`engine.pathFilters.${job.path_filter_reason}`) }}</dd>
          </div>
          <div v-if="job.queue_reasons?.length || job.queue_reason">
            <dt>{{ t('runners.waitingReason') }}</dt>
            <dd>{{ waitingLabel }}</dd>
          </div>
          <div v-if="job.queue_wait_ms != null">
            <dt>{{ t('runners.waitingFor') }}</dt>
            <dd>{{ formatDuration(Math.round(job.queue_wait_ms / 1000), locale) }}</dd>
          </div>
          <div v-if="attempt">
            <dt>{{ t('logs.attempt') }}</dt><dd>#{{ attempt.number }} · {{ t(`engine.state.${attempt.status}`) }}</dd>
          </div>
          <div v-if="attempt?.created_at">
            <dt>{{ t('polish.leased') }}</dt><dd>{{ formatStamp(attempt.created_at, locale) }}</dd>
          </div>
          <div v-if="attempt?.finished_at">
            <dt>{{ t('engine.finished') }}</dt><dd>{{ formatStamp(attempt.finished_at, locale) }}</dd>
          </div>
          <div v-if="context?.environment">
            <dt>{{ t('deployments.title') }}</dt><dd><RouterLink :to="{name: 'environments', query: { project: projectId, environment: context.environment }}">{{ context.environment }}</RouterLink></dd>
          </div>
          <div v-if="context?.network">
            <dt>{{ t('deployments.network') }}</dt><dd>{{ context.network }} · {{ context.network_enforced || 'runner' }}</dd>
          </div>
          <div v-if="context?.deployment">
            <dt>{{ t('deployments.result') }}</dt><dd>{{ context.deployment.result }} · {{ context.deployment.health }}</dd>
          </div>
          <div v-if="context && Array.isArray(context.services) && context.services.length">
            <dt>{{ t('polish.steps') }}</dt><dd>{{ context.services.length }}</dd>
          </div>
          <div v-if="context?.reason">
            <dt>{{ t('polish.gateReason') }}</dt><dd>{{ te(`polish.gates.${context.reason}`) ? t(`polish.gates.${context.reason}`) : context.reason }}</dd>
          </div>
        </dl>
      </TabsContent>
      <TabsContent
        value="artifacts"
        class="inspector-content"
      >
        <SkeletonBlock v-if="loading" />
        <p
          v-else-if="failed"
          class="alert"
          role="alert"
        >
          {{ t('errors.request_failed') }}
        </p>
        <p
          v-else-if="!files.length"
          class="caption"
        >
          {{ t('polish.noJobArtifacts') }}
        </p>
        <ul
          v-else
          class="plain-list"
        >
          <li
            v-for="file in files"
            :key="file.id"
          >
            <code>{{ file.path }}</code>
            <a
              class="btn"
              data-variant="outline"
              :href="`/api/v1/artifacts/${file.id}`"
            ><AppIcon name="download" />{{ t('artifacts.download') }}</a>
          </li>
        </ul>
      </TabsContent>
    </TabsRoot>
  </section>
</template>
