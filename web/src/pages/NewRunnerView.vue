<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
import AppIcon from '../components/AppIcon.vue'
import AppModal from '../components/AppModal.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { apiCode, canManage } from '../api/identity'
import { createRunner, listRunners, regenerateEnrollment, runnerAction, type Enrollment } from '../api/runners'
import { useIdentityText } from '../composables/identityText'
import { formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const router = useRouter()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const toast = useToasts()
const { organizations, selected, ready } = storeToRefs(workspace)
const manageable = computed(() => organizations.value.filter(org => canManage(org.role)))
const organizationID = ref('')
const name = ref('')
const tags = ref('')
const concurrency = ref(1)
const isProtected = ref(false)
const pending = ref('')
const error = ref('')
const enrollment = ref<Enrollment>()
const confirmation = ref(false)
const verified = ref(false)
const step = ref<'runnerConfig' | 'installation' | 'verify'>('runnerConfig')
const instructions = ref<keyof Enrollment['install']>('cli')
const steps = ['runnerConfig', 'installation', 'verify'] as const
const installModes = [
  { key: 'cli', label: 'CLI' },
  { key: 'systemd', label: 'systemd' },
  { key: 'compose', label: 'Docker Compose' },
] as const

watch(manageable, items => {
  if (!items.some(item => item.id === organizationID.value)) {
    organizationID.value = items.find(item => item.id === selected.value)?.id ?? items[0]?.id ?? ''
  }
}, { immediate: true })

function close() {
  void router.replace({ name: 'runners' })
}

async function generate() {
  if (pending.value || !manageable.value.some(item => item.id === organizationID.value) || !name.value.trim()) return
  pending.value = 'generate'
  error.value = ''
  try {
    const result = await createRunner(session.csrf, organizationID.value, {
      name: name.value.trim(),
      tags: [...new Set(tags.value.split(',').map(tag => tag.trim()).filter(Boolean))],
      concurrency: concurrency.value,
      protected: isProtected.value,
    })
    if (result.status === 201 && result.body?.enrollment_token) {
      enrollment.value = result.body
      step.value = 'installation'
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function regenerate() {
  if (pending.value || !enrollment.value) return
  pending.value = 'regenerate'
  error.value = ''
  try {
    const result = await regenerateEnrollment(session.csrf, enrollment.value.runner.id)
    if (result.status === 201 && result.body?.enrollment_token) {
      enrollment.value = { ...enrollment.value, ...result.body }
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function revoke() {
  if (pending.value || !enrollment.value) return
  pending.value = 'revoke'
  confirmation.value = false
  error.value = ''
  try {
    const result = await runnerAction(session.csrf, enrollment.value.runner.id, 'revoke')
    if (result.status === 204) {
      enrollment.value = undefined
      step.value = 'runnerConfig'
      toast.push('success', t('redesign.actionDone'))
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function verify() {
  if (pending.value || !enrollment.value) return
  step.value = 'verify'
  pending.value = 'verify'
  error.value = ''
  try {
    const result = await listRunners(enrollment.value.runner.organization_id)
    if (result.status !== 200) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    const runner = result.body.items.find(item => item.id === enrollment.value?.runner.id)
    if (!runner || runner.status === 'revoked') {
      error.value = errorText('unknown')
      return
    }
    verified.value = runner.status === 'online' && runner.heartbeat_received
    enrollment.value.runner = runner
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    toast.push('success', t('redesign.copied'))
  } catch {
    toast.push('error', t('redesign.copyError'))
  }
}
</script>

<template>
  <AppDrawer
    :open="true"
    :title="t('runners.newTitle')"
    :description="t('runners.newSummary')"
    @update:open="!$event && close()"
  >
    <ol class="wizard-steps">
      <li
        v-for="(item, index) in steps"
        :key="item"
        :aria-current="step === item ? 'step' : undefined"
        :data-done="steps.indexOf(step) > index"
      >
        <span>{{ index + 1 }}</span>{{ t(`redesign.${item}`) }}
      </li>
    </ol>
    <p
      v-if="error"
      class="alert"
      role="alert"
    >
      {{ error }}
    </p>
    <SkeletonBlock v-if="!ready" />
    <p
      v-else-if="!manageable.length"
      class="summary"
    >
      {{ t('identity.forbidden') }}
    </p>
    <form
      v-else-if="step === 'runnerConfig'"
      class="runner-wizard-form"
      @submit.prevent="generate"
    >
      <div class="wizard-section">
        <h3>{{ t('redesign.runnerConfig') }}</h3><span class="badge">{{ t('redesign.executor') }} · Docker</span>
      </div>
      <label
        class="field"
        for="new-runner-org"
      >
        <span>{{ t('runners.organization') }}</span>
        <select
          id="new-runner-org"
          v-model="organizationID"
        >
          <option
            v-for="org in manageable"
            :key="org.id"
            :value="org.id"
          >{{ org.name }}</option>
        </select>
      </label>
      <label
        class="field"
        for="new-runner-name"
      ><span>{{ t('runners.name') }}</span><input
        id="new-runner-name"
        v-model="name"
        required
        maxlength="80"
        placeholder="docker-01"
      ></label>
      <label
        class="field"
        for="new-runner-tags"
      ><span>{{ t('runners.tags') }}</span><input
        id="new-runner-tags"
        v-model="tags"
        placeholder="linux, docker"
      ></label>
      <label
        class="field"
        for="new-runner-slots"
      ><span>{{ t('runners.slots') }}</span><input
        id="new-runner-slots"
        v-model.number="concurrency"
        type="number"
        min="1"
        max="20"
        required
      ></label>
      <label class="check"><input
        v-model="isProtected"
        type="checkbox"
      ><span>{{ t('runners.protected') }}</span></label>
      <div class="wizard-footer">
        <AppButton
          type="submit"
          :pending="pending === 'generate'"
        >
          <AppIcon name="key" />{{ t('runners.generate') }}
        </AppButton>
      </div>
    </form>
    <div
      v-else-if="step === 'installation' && enrollment"
      class="runner-install"
    >
      <h3>{{ t('runners.install') }}</h3>
      <p class="caption">
        {{ t('runners.tokenOnce') }}
      </p>
      <div class="code-copy">
        <code id="enrollment-token">{{ enrollment.enrollment_token }}</code>
        <button
          type="button"
          class="icon-button"
          :title="t('redesign.copy')"
          :aria-label="t('redesign.copy')"
          @click="copy(enrollment.enrollment_token)"
        >
          <AppIcon name="copy" />
        </button>
      </div>
      <p class="caption">
        {{ t('redesign.expires', { time: formatStamp(enrollment.expires_at, locale) }) }}
      </p>
      <div
        class="segmented install-options"
        role="group"
        :aria-label="t('runners.install')"
      >
        <button
          v-for="mode in installModes"
          :key="mode.key"
          type="button"
          :aria-pressed="instructions === mode.key"
          @click="instructions = mode.key"
        >
          {{ mode.label }}
        </button>
      </div>
      <div class="code-copy">
        <pre>{{ enrollment.install[instructions] }}</pre>
        <button
          type="button"
          class="icon-button"
          :title="t('redesign.copy')"
          :aria-label="t('redesign.copy')"
          @click="copy(enrollment.install[instructions])"
        >
          <AppIcon name="copy" />
        </button>
      </div>
      <div class="wizard-footer">
        <AppButton
          variant="secondary"
          :disabled="pending !== ''"
          @click="regenerate"
        >
          {{ t('runners.regenerate') }}
        </AppButton>
        <AppButton
          variant="ghost"
          :disabled="pending !== ''"
          @click="confirmation = true"
        >
          {{ t('runners.revoke') }}
        </AppButton>
        <AppButton
          :disabled="pending !== ''"
          @click="verify"
        >
          {{ t('redesign.verify') }} <AppIcon name="arrow" />
        </AppButton>
      </div>
    </div>
    <div
      v-else-if="enrollment"
      class="runner-verify"
    >
      <h3>{{ enrollment.runner.name }} <StatusBadge :status="enrollment.runner.status" /></h3>
      <p
        class="summary"
        role="status"
      >
        {{ t(verified ? 'redesign.connected' : 'redesign.waitingRunner') }}
      </p>
      <p
        v-if="enrollment.runner.last_heartbeat"
        class="caption"
      >
        {{ formatStamp(enrollment.runner.last_heartbeat, locale) }}
      </p>
      <div class="wizard-footer">
        <AppButton
          v-if="!verified"
          variant="secondary"
          :disabled="pending !== ''"
          @click="step = 'installation'"
        >
          <AppIcon name="left" />{{ t('runners.install') }}
        </AppButton>
        <AppButton
          v-if="!verified"
          :pending="pending === 'verify'"
          @click="verify"
        >
          <AppIcon name="refresh" />{{ t('redesign.verifyRunner') }}
        </AppButton>
        <AppButton
          v-else
          @click="close"
        >
          {{ t('shell.close') }}
        </AppButton>
      </div>
    </div>
    <AppModal
      :open="confirmation"
      :title="`${t('runners.revokeTitle')} · ${enrollment?.runner.name ?? ''}`"
      :description="t('runners.revokeBody')"
      @update:open="confirmation = $event"
    >
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          @click="confirmation = false"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :pending="pending === 'revoke'"
          @click="revoke"
        >
          {{ t('runners.revoke') }}
        </AppButton>
      </div>
    </AppModal>
  </AppDrawer>
</template>
