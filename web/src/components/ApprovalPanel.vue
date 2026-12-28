<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import AppButton from './AppButton.vue'
import AppModal from './AppModal.vue'
import { apiCode } from '../api/identity'
import { decideApproval, type ApprovalRecord } from '../api/deployments'
import { approvalDecisionError } from '../features/approvalError'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'

const props = defineProps<{ item: ApprovalRecord; projectId?: string; disabled?: boolean }>()
const emit = defineEmits<{ decided: [keepError?: boolean]; failed: [message: string] }>()
const { t, te } = useI18n()
const session = useSessionStore()
const toasts = useToasts()
const comment = ref('')
const pending = ref('')
const error = ref('')
const confirm = ref<'approve' | 'reject' | ''>('')
const review = ref(false)
const plan = computed(() => props.item.infrastructure_plan)
const counts = computed(() => plan.value?.report)
const noop = computed(() => counts.value && counts.value.create + counts.value.update + counts.value.delete + counts.value.replace === 0)
const destructive = computed(() => Boolean(plan.value && (plan.value.report.delete || plan.value.report.replace)))
const deny = computed(() => {
  switch (props.item.deny_reason) {
    case 'self_approval': return t('ops.selfApproval')
    case 'already_approved': return t('ops.alreadyApproved')
    case 'missing_permission': return t('ops.missingApprove')
    case 'expired': return t('ops.approvalExpired')
    case 'stale': return t('ops.approvalStale')
    default: return ''
  }
})
const statusLabel = computed(() => {
  if (props.item.status === 'pending') return t('engine.state.awaiting_approval')
  const key = `engine.state.${props.item.status}`
  return te(key) ? t(key) : props.item.status
})

async function copy(value?: string) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    toasts.push('success', t('redesign.actionDone'))
  } catch {
    error.value = t('errors.network')
  }
}

const actionable = computed(() => !props.disabled && props.item.status === 'pending')
watch([actionable, () => props.item.can_approve, () => props.item.can_reject,
  () => props.item.id, () => props.item.payload_digest, () => plan.value?.sha256], () => {
  review.value = false
  confirm.value = ''
})

async function decide(decision: 'approve' | 'reject') {
  if (pending.value || !actionable.value || !(decision === 'approve' ? props.item.can_approve : props.item.can_reject)) return
  pending.value = decision
  confirm.value = ''
  review.value = false
  error.value = ''
  try {
    const result = await decideApproval(session.csrf, props.item.id, decision, comment.value)
    if (result.status !== 204 && result.status !== 200) {
      error.value = t(approvalDecisionError(result.status, apiCode(result.body)))
      emit('failed', error.value)
      if (result.status === 409 || result.status === 404 || result.status === 403) emit('decided', true)
      return
    }
    toasts.push('success', t('redesign.actionDone'))
    emit('decided')
  } catch {
    error.value = t('errors.network')
    emit('failed', error.value)
    emit('decided', true)
  } finally {
    pending.value = ''
  }
}
</script>

<template>
  <article class="approval-panel">
    <header>
      <strong>{{ item.environment_name || t('deployments.approvals') }}</strong>
      <span>{{ statusLabel }}</span>
      <span>{{ t('ops.requiredApprovals') }}: {{ item.received_count ?? 0 }} / {{ item.required_count }}</span>
    </header>
    <p
      v-if="!projectId || item.commit_sha"
      class="approval-source"
    >
      <RouterLink
        v-if="!projectId"
        :to="{ name: 'pipeline', params: { id: item.pipeline_id }, query: { job: item.job_id } }"
      >
        {{ t('ops.openRun') }}
      </RouterLink>
      <code v-if="item.commit_sha">{{ item.commit_sha.slice(0, 12) }}</code>
    </p>
    <p v-if="item.expires_at">
      {{ t('states.expires') }} {{ new Date(item.expires_at).toLocaleString() }}
    </p>
    <p
      v-else-if="item.status === 'pending'"
      class="caption"
    >
      {{ t('ux05.approvalNoExpiry') }}
    </p>
    <div
      v-if="plan"
      class="plan-review"
    >
      <strong>{{ plan.state_name }} · {{ plan.producer_job }}</strong>
      <p>{{ plan.report.tool }} {{ plan.report.version }} · {{ t('planReview.counts', plan.report) }}</p>
      <p v-if="noop">
        {{ t('ops.planNoop') }}
      </p>
      <p
        v-else-if="!counts"
        class="alert"
        role="status"
      >
        {{ t('planReview.unavailable') }}
      </p>
      <p
        v-if="destructive"
        class="alert"
        role="status"
      >
        {{ t('planReview.destructive') }}
      </p>
    </div>
    <p
      v-else-if="item.payload_digest"
      class="caption approval-digest"
    >
      {{ t('ops.payloadDigest') }}
      <code :title="item.payload_digest">{{ item.payload_digest.slice(0, 18) }}…{{ item.payload_digest.slice(-8) }}</code>
    </p>
    <p
      v-if="deny && item.status === 'pending'"
      class="caption"
    >
      {{ deny }}
    </p>
    <p
      v-if="error"
      class="alert"
      role="alert"
    >
      {{ error }}
    </p>
    <label
      v-if="item.status === 'pending' && (item.can_approve || item.can_reject)"
      class="approval-comment"
    >{{ t('deployments.comment') }}
      <input
        v-model="comment"
        class="app-control"
        maxlength="500"
      >
    </label>
    <div class="row-actions">
      <AppButton
        v-if="item.status === 'pending' && item.can_approve"
        type="button"
        :pending="pending === 'approve'"
        :disabled="pending !== '' || disabled"
        @click="review = true"
      >
        {{ t('ux05.reviewApprove') }}
      </AppButton>
      <AppButton
        v-if="item.status === 'pending' && item.can_reject"
        variant="outline"
        type="button"
        :pending="pending === 'reject'"
        :disabled="pending !== '' || disabled"
        @click="confirm = 'reject'"
      >
        {{ t('deployments.reject') }}
      </AppButton>
    </div>
    <details class="approval-technical">
      <summary>{{ t('ux05.technical') }}</summary>
      <p>
        {{ t('ops.pipeline') }}: <code>{{ item.pipeline_id }}</code>
        <AppButton
          variant="ghost"
          size="sm"
          @click="copy(item.pipeline_id)"
        >
          {{ t('ux05.copy') }}
        </AppButton>
      </p>
      <p>
        {{ t('ops.job') }}: <code>{{ item.job_id }}</code>
        <AppButton
          variant="ghost"
          size="sm"
          @click="copy(item.job_id)"
        >
          {{ t('ux05.copy') }}
        </AppButton>
      </p>
      <p v-if="item.snapshot_id">
        {{ t('ops.snapshot') }}: <code>{{ item.snapshot_id }}</code>
        <AppButton
          variant="ghost"
          size="sm"
          @click="copy(item.snapshot_id)"
        >
          {{ t('ux05.copy') }}
        </AppButton>
      </p>
      <p v-if="item.payload_digest">
        {{ t('ops.payloadDigest') }}: <code>{{ item.payload_digest }}</code>
        <AppButton
          variant="ghost"
          size="sm"
          @click="copy(item.payload_digest)"
        >
          {{ t('ux05.copy') }}
        </AppButton>
      </p>
      <p v-if="item.initiator_id">
        {{ t('ops.initiator') }}: <code>{{ item.initiator_id }}</code>
      </p>
      <p v-if="plan">
        <code :title="plan.sha256">{{ plan.sha256 }}</code>
        <AppButton
          variant="ghost"
          size="sm"
          @click="copy(plan.sha256)"
        >
          {{ t('ux05.copy') }}
        </AppButton>
      </p>
      <p v-if="plan?.report.provider_lock_sha256">
        lock {{ plan.report.provider_lock_sha256 }}
      </p>
      <p v-if="plan">
        {{ t('planReview.published') }} {{ new Date(plan.published_at).toLocaleString() }}
      </p>
    </details>
    <AppModal
      :open="review"
      :title="t('ux05.reviewApprove')"
      :description="t('ops.confirmApprove')"
      @update:open="!$event && (review = false)"
    >
      <p>{{ item.environment_name || item.environment_id }} · <code v-if="item.commit_sha">{{ item.commit_sha.slice(0, 12) }}</code></p>
      <div
        v-if="plan"
        class="plan-review"
      >
        <strong>{{ plan.state_name }} · {{ plan.producer_job }}</strong>
        <p>{{ t('planReview.counts', plan.report) }}</p>
        <p v-if="noop">
          {{ t('ops.planNoop') }}
        </p>
        <p
          v-if="destructive"
          class="alert"
          role="status"
        >
          {{ t('planReview.destructive') }}
        </p>
        <ul v-if="plan.report.resources?.length">
          <li
            v-for="resource in plan.report.resources"
            :key="resource.address + resource.action"
          >
            <code>{{ resource.action }}</code> {{ resource.type }} · {{ resource.address }}
          </li>
        </ul>
        <p><code>{{ plan.sha256 }}</code></p>
      </div>
      <div class="row-actions">
        <AppButton
          variant="secondary"
          @click="review = false"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          :variant="destructive ? 'danger' : 'primary'"
          :pending="pending !== ''"
          @click="decide('approve')"
        >
          {{ t('deployments.approve') }}
        </AppButton>
      </div>
    </AppModal>
    <AppModal
      :open="confirm !== ''"
      :title="t('deployments.reject')"
      :description="t('ops.confirmReject')"
      @update:open="!$event && (confirm = '')"
    >
      <div class="row-actions">
        <AppButton
          variant="secondary"
          @click="confirm = ''"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :pending="pending !== ''"
          @click="confirm && decide(confirm)"
        >
          {{ t('deployments.reject') }}
        </AppButton>
      </div>
    </AppModal>
  </article>
</template>

<style scoped>
.approval-panel { display: grid; gap: 8px; min-width: 0; }
.approval-panel .caption { overflow-wrap: break-word; }
.approval-panel code { overflow-wrap: anywhere; }
.approval-digest { display: grid; gap: 4px; }
.approval-digest code { display: block; font-size: 11px; line-height: 1.4; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.approval-panel header, .row-actions, .approval-source { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.approval-comment { display: grid; gap: 4px; }
.approval-comment .app-control { width: 100%; }
.plan-review { overflow-wrap: anywhere; }
.plan-review ul { margin: 0; padding-left: 1.2rem; }
.approval-technical { overflow-wrap: anywhere; }
.approval-technical summary { cursor: pointer; }
</style>
