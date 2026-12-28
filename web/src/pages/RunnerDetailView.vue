<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
import AppModal from '../components/AppModal.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { apiCode, canManage } from '../api/identity'
import { getDistribution } from '../api/distribution'
import { archiveRunner, getRunner, regenerateEnrollment, type Enrollment, type RunnerRecord } from '../api/runners'
import { useDistributionText } from '../composables/distributionText'
import { useIdentityText } from '../composables/identityText'
import { formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

const props = defineProps<{ id: string }>()
const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const { catalogText } = useDistributionText()
const router = useRouter()
const workspace = useWorkspaceStore()
const session = useSessionStore()
const toasts = useToasts()
const runner = ref<RunnerRecord>()
const loading = ref(false)
const loadError = ref('')
const actionError = ref('')
const pending = ref(false)
const confirm = ref<'rotate' | 'archive'>()
const enrollment = ref<Pick<Enrollment, 'enrollment_token' | 'expires_at' | 'install'>>()
const doctorCommand = 'aproximity-runner doctor --config /etc/aflow/runner.json --data-dir /var/lib/aflow --json'
const availableVersion = ref('')
const availableSource = ref('')
const availableTrust = ref('')
const availableDetail = ref('')
const manageable = computed(() => canManage(workspace.organizations.find(item => item.id === runner.value?.organization_id)?.role ?? ''))
const tabs = ['overview', 'jobs', 'configuration', 'connection', 'activity', 'diagnostics'] as const
const statusText = computed(() => {
  const value = runner.value?.status === 'revoked' ? 'revoked' : runner.value?.connectivity ?? runner.value?.status
  return value ? t(`runners.state.${value}`) : '—'
})
const safeToRotate = computed(() => manageable.value && runner.value?.status !== 'revoked' && runner.value?.active_attempts === 0)
let revision = 0
let timer: number

async function refresh() {
  const request = ++revision
  loading.value = true
  loadError.value = ''
  try {
    const result = await getRunner(props.id)
    if (request !== revision) return
    if (result.status === 200) runner.value = result.body
    else loadError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (request === revision) loadError.value = errorText('network')
  } finally {
    if (request === revision) loading.value = false
  }
}
watch(() => props.id, () => {
  runner.value = undefined
  enrollment.value = undefined
  confirm.value = undefined
  actionError.value = ''
  void refresh()
}, { immediate: true })
onMounted(() => {
  timer = window.setInterval(() => { if (!pending.value && !loading.value) void refresh() }, 10000)
  void getDistribution().then((result) => {
    if (result.status !== 200 || !result.body) return
    availableVersion.value = result.body.recommended_version || result.body.manifest?.version || (result.body.compatible_versions || []).join(', ')
    availableSource.value = result.body.source || ''
    availableTrust.value = result.body.trust || ''
    availableDetail.value = result.body.detail || ''
  })
})
onUnmounted(() => { revision++; window.clearInterval(timer) })

async function rotate() {
  if (!safeToRotate.value || pending.value) return
  const id = props.id
  confirm.value = undefined
  pending.value = true
  actionError.value = ''
  try {
    const result = await regenerateEnrollment(session.csrf, id)
    if (id !== props.id) return
    if (result.status === 201) enrollment.value = result.body
    else actionError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (id === props.id) actionError.value = errorText('network')
  } finally {
    pending.value = false
  }
}
async function archive() {
  if (!manageable.value || runner.value?.status !== 'revoked' || pending.value) return
  const id = props.id
  pending.value = true
  confirm.value = undefined
  actionError.value = ''
  try {
    const result = await archiveRunner(session.csrf, id)
    if (id !== props.id) return
    if (result.status === 204) {
      toasts.push('success', t('redesign.actionDone'))
      await router.replace({ name: 'runners' })
    } else actionError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (id === props.id) actionError.value = errorText('network')
  } finally {
    pending.value = false
  }
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    toasts.push('success', t('redesign.copied'))
  } catch {
    toasts.push('error', t('redesign.copyError'))
  }
}
</script>

<template>
  <AppDrawer
    :open="true"
    :title="runner?.name ?? t('runners.details')"
    @update:open="!$event && router.replace({ name: 'runners' })"
  >
    <p
      v-if="loadError || actionError"
      class="alert"
      role="alert"
    >
      {{ loadError || actionError }}
    </p>
    <SkeletonBlock v-if="loading && !runner" />
    <TabsRoot
      v-if="runner"
      default-value="overview"
    >
      <TabsList
        class="segmented runner-detail-tabs"
        :aria-label="t('runners.details')"
      >
        <TabsTrigger
          v-for="item in tabs"
          :key="item"
          :value="item"
        >
          {{ t(`runners.detail.${item}`) }}
        </TabsTrigger>
      </TabsList>
      <TabsContent value="overview">
        <dl class="runner-facts">
          <dt>{{ t('runners.detail.connection') }}</dt><dd>{{ statusText }}</dd>
          <dt>{{ t('runners.administrative') }}</dt><dd>{{ t(`runners.state.${runner.administrative_state ?? runner.status}`) }}</dd>
          <dt>{{ t('redesign.executor') }}</dt><dd>{{ runner.executor === 'docker' ? 'Docker' : runner.executor }}</dd>
        </dl>
        <AppButton
          v-if="manageable && runner.status === 'revoked'"
          variant="danger"
          :pending="pending"
          @click="confirm = 'archive'"
        >
          {{ t('runners.archive') }}
        </AppButton>
      </TabsContent>
      <TabsContent value="jobs">
        <dl class="runner-facts">
          <dt>{{ t('runners.activeJobs') }}</dt><dd>{{ runner.active_attempts ?? '—' }}</dd>
          <dt>{{ t('dashboard.slots') }}</dt><dd>{{ runner.available_slots ?? '—' }}</dd>
        </dl>
      </TabsContent>
      <TabsContent value="configuration">
        <dl class="runner-facts">
          <dt>{{ t('runners.tags') }}</dt><dd>{{ runner.tags.join(', ') || '—' }}</dd>
          <dt>{{ t('runners.slots') }}</dt><dd>{{ runner.concurrency }}</dd>
          <dt>{{ t('runners.protected') }}</dt><dd>{{ t(runner.protected ? 'status.yes' : 'status.no') }}</dd>
        </dl>
        <AppButton
          v-if="manageable"
          variant="secondary"
          :disabled="!safeToRotate"
          :pending="pending"
          @click="confirm = 'rotate'"
        >
          {{ t('runners.rotate') }}
        </AppButton>
        <div
          v-if="enrollment"
          class="runner-install"
        >
          <p class="caption">
            {{ t('runners.tokenOnce') }}
          </p>
          <div class="code-copy">
            <code>{{ enrollment.enrollment_token }}</code><AppButton
              variant="ghost"
              @click="copy(enrollment.enrollment_token)"
            >
              {{ t('redesign.copy') }}
            </AppButton>
          </div>
          <p class="caption">
            {{ t('redesign.expires', { time: formatStamp(enrollment.expires_at, locale) }) }}
          </p>
          <div class="code-copy">
            <pre>{{ enrollment.install.cli }}</pre>
            <AppButton
              variant="ghost"
              @click="copy(enrollment.install.cli)"
            >
              {{ t('redesign.copy') }}
            </AppButton>
          </div>
        </div>
      </TabsContent>
      <TabsContent value="connection">
        <dl class="runner-facts">
          <dt>{{ t('runners.endpoint') }}</dt><dd>{{ runner.server_endpoint || '—' }}</dd>
          <dt>{{ t('runners.protocol') }}</dt><dd>{{ runner.protocol_version ?? '—' }}{{ runner.protocol_version && runner.protocol_version > 2 ? ` · ${t('runners.verifyIncompatible')}` : '' }}</dd>
          <dt>{{ t('status.version') }}</dt><dd>{{ runner.version || '—' }}</dd>
          <dt>{{ t('distribution.availableVersion') }}</dt><dd>{{ availableVersion || catalogText('detail', availableDetail) }}</dd>
          <dt>{{ t('distribution.activeSource') }}</dt><dd>{{ catalogText('sourceLabel', availableSource) }}</dd>
          <dt>{{ t('distribution.trust') }}</dt><dd>{{ catalogText('trustLabel', availableTrust) }}</dd>
          <dt>{{ t('redesign.lastSeen') }}</dt><dd>{{ formatStamp(runner.last_heartbeat, locale) }}</dd>
        </dl>
        <p
          v-if="runner.server_endpoint?.startsWith('http:')"
          class="alert"
        >
          {{ t('runners.httpWarning') }}
        </p>
        <p class="caption">
          {{ t('runners.manualUpgrade') }}
        </p>
      </TabsContent>
      <TabsContent value="activity">
        <dl class="runner-facts">
          <dt>{{ t('redesign.lastSeen') }}</dt><dd>{{ formatStamp(runner.last_heartbeat, locale) }}</dd>
        </dl>
      </TabsContent>
      <TabsContent value="diagnostics">
        <dl class="runner-facts">
          <dt>{{ t('runners.executorHealth') }}</dt><dd>{{ runner.executor_healthy === undefined ? '—' : t(runner.executor_healthy ? 'runners.executorAvailable' : 'runners.executorUnavailable') }}</dd>
        </dl>
        <div class="code-copy">
          <pre>{{ doctorCommand }}</pre>
          <AppButton
            variant="ghost"
            @click="copy(doctorCommand)"
          >
            {{ t('redesign.copy') }}
          </AppButton>
        </div>
      </TabsContent>
    </TabsRoot>
    <AppModal
      :open="Boolean(confirm)"
      :title="t(confirm === 'archive' ? 'runners.archive' : 'runners.rotate')"
      :description="t(confirm === 'archive' ? 'runners.archiveBody' : 'runners.rotateBody')"
      @update:open="!$event && (confirm = undefined)"
    >
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          @click="confirm = undefined"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          @click="confirm === 'archive' ? archive() : rotate()"
        >
          {{ t(confirm === 'archive' ? 'runners.archive' : 'runners.rotate') }}
        </AppButton>
      </div>
    </AppModal>
  </AppDrawer>
</template>
