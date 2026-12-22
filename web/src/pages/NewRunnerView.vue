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
import { createDownloadGrant, getInstallInstructions, type InstallInstructions } from '../api/distribution'
import { createRunner, getRunner, regenerateEnrollment, runnerAction, runnerConnection, type Enrollment } from '../api/runners'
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
const instructions = ref('apt')
const runnerArch = ref('amd64')
const downloadCommand = ref('')
const downloadError = ref('')
const installDoc = ref<InstallInstructions>()
const installLoadError = ref('')

async function downloadInstructions() {
  downloadError.value = ''
  downloadCommand.value = ''
  pending.value = 'download'
  try {
    const result = await createDownloadGrant(session.csrf, 'linux', runnerArch.value, instructions.value === 'deb' ? 'deb' : 'binary')
    if (result.status !== 201 || !result.body?.command) {
      downloadError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    downloadCommand.value = result.body.command
  } catch {
    downloadError.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

const steps = ['runnerConfig', 'runnerConnection', 'runnerToken', 'installation', 'verify'] as const
const step = ref<(typeof steps)[number]>('runnerConfig')
const endpoint = ref('')
const allowHTTP = ref(false)
const customCA = ref(false)
const usesHTTP = computed(() => endpoint.value.trim().startsWith('http:'))
let connectionRequest = 0
const installModes = [
  { key: 'apt', label: 'APT' },
  { key: 'deb', label: 'DEB' },
  { key: 'compose', label: 'Docker Compose' },
  { key: 'binary', label: 'Binary' },
] as const

async function loadInstallInstructions() {
  installLoadError.value = ''
  try {
    const result = await getInstallInstructions(runnerArch.value)
    if (result.status === 200 && result.body) {
      installDoc.value = result.body
      return
    }
    installDoc.value = undefined
    installLoadError.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    installDoc.value = undefined
    installLoadError.value = errorText('network')
  }
}

watch([runnerArch, step], ([, current]) => {
  if (current === 'installation') void loadInstallInstructions()
})

const selectedMethod = computed(() => installDoc.value?.methods?.[instructions.value])
const selectedText = computed(() => {
  const method = selectedMethod.value
  if (!method?.available) return ''
  return [method.text, method.compose, method.env_example].filter(Boolean).join('\n')
})
const verifyLabel = computed(() => {
  const runner = enrollment.value?.runner
  if (!runner) return 'redesign.waitingRunner'
  if (runner.status === 'revoked') return 'runners.verifyRevoked'
  if (enrollment.value && Date.parse(enrollment.value.expires_at) < Date.now() && !runner.heartbeat_received) return 'runners.verifyExpired'
  if (verified.value) return 'redesign.connected'
  if ((runner.protocol_version ?? 0) > 2) return 'runners.verifyIncompatible'
  return 'redesign.waitingRunner'
})

watch(manageable, items => {
  if (!items.some(item => item.id === organizationID.value)) {
    organizationID.value = items.find(item => item.id === selected.value)?.id ?? items[0]?.id ?? ''
  }
}, { immediate: true })

watch(organizationID, async id => {
  const request = ++connectionRequest
  endpoint.value = ''
  allowHTTP.value = false
  if (!id) return
  try {
    const result = await runnerConnection(id)
    if (request !== connectionRequest || result.status !== 200) return
    allowHTTP.value = result.body.allow_http
    const currentURL = window.location.origin
    endpoint.value ||= result.body.server_url || (allowHTTP.value || window.location.protocol === 'https:' ? currentURL : '')
  } catch {
    if (request === connectionRequest) error.value = errorText('network')
  }
}, { immediate: true })

function close() {
  void router.replace({ name: 'runners' })
}

async function generate() {
  if (pending.value || !manageable.value.some(item => item.id === organizationID.value) || !name.value.trim() || !endpoint.value.trim()) return
  pending.value = 'generate'
  error.value = ''
  try {
    const result = await createRunner(session.csrf, organizationID.value, {
      name: name.value.trim(),
      tags: [...new Set(tags.value.split(',').map(tag => tag.trim()).filter(Boolean))],
      concurrency: concurrency.value,
      protected: isProtected.value,
      server_url: endpoint.value.trim(),
      custom_ca: !usesHTTP.value && customCA.value,
    })
    if (result.status === 201 && result.body?.enrollment_token) {
      enrollment.value = result.body
      step.value = 'runnerToken'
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
      enrollment.value = { ...enrollment.value, enrollment_token: result.body.enrollment_token, expires_at: result.body.expires_at }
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
    const id = enrollment.value.runner.id
    const result = await getRunner(id)
    if (result.status !== 200) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    const runner = result.body
    if (!runner || runner.status === 'revoked') {
      error.value = errorText('unknown')
      return
    }
    verified.value = (runner.connectivity === 'online' || runner.status === 'online') && runner.heartbeat_received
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
      @submit.prevent="step = 'runnerConnection'"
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
        >
          {{ t('runners.continue') }} <AppIcon name="arrow" />
        </AppButton>
      </div>
    </form>
    <form
      v-else-if="step === 'runnerConnection'"
      class="runner-wizard-form"
      @submit.prevent="generate"
    >
      <label
        class="field"
        for="runner-endpoint"
      >
        <span>{{ t('runners.endpoint') }}</span>
        <input
          id="runner-endpoint"
          v-model="endpoint"
          type="url"
          placeholder="https://ci.example.com"
          maxlength="1024"
          required
        >
      </label>
      <label
        v-if="!usesHTTP"
        class="check"
      >
        <input
          v-model="customCA"
          type="checkbox"
        ><span>{{ t('runners.customCA') }}</span>
      </label>
      <p
        v-else
        class="alert"
        role="status"
      >
        {{ t(allowHTTP ? 'runners.httpWarning' : 'runners.httpDisabled') }}
      </p>
      <div class="wizard-footer">
        <AppButton
          variant="secondary"
          @click="step = 'runnerConfig'"
        >
          {{ t('runners.back') }}
        </AppButton>
        <AppButton
          type="submit"
          :pending="pending === 'generate'"
          :disabled="usesHTTP && !allowHTTP"
        >
          <AppIcon name="key" />{{ t('runners.generate') }}
        </AppButton>
      </div>
    </form>
    <div
      v-else-if="step === 'runnerToken' && enrollment"
      class="runner-install"
    >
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
        <AppButton @click="step = 'installation'">
          {{ t('runners.install') }} <AppIcon name="arrow" />
        </AppButton>
      </div>
    </div>
    <div
      v-else-if="step === 'installation' && enrollment"
      class="runner-install"
    >
      <p class="caption">
        {{ t('runners.tokenStdin') }}
      </p>
      <p class="caption">
        {{ t('runners.interactiveHint') }}
      </p>
      <p class="caption">
        {{ t('runners.automatedHint') }}
      </p>
      <label
        class="field"
        for="runner-arch"
      >
        <span>{{ t('distribution.arch') }}</span>
        <select
          id="runner-arch"
          v-model="runnerArch"
        >
          <option value="amd64">amd64</option>
          <option value="arm64">arm64</option>
        </select>
      </label>
      <AppButton
        variant="secondary"
        :pending="pending === 'download'"
        :disabled="pending !== ''"
        @click="downloadInstructions"
      >
        {{ t('distribution.command') }}
      </AppButton>
      <p
        v-if="downloadError"
        class="alert"
        role="alert"
      >
        {{ downloadError }}
      </p>
      <div
        v-if="downloadCommand"
        class="code-copy"
      >
        <pre>{{ downloadCommand }}</pre>
        <button
          type="button"
          class="icon-button"
          :aria-label="t('redesign.copy')"
          @click="copy(downloadCommand)"
        >
          {{ t('redesign.copy') }}
        </button>
      </div>
      <p
        v-if="customCA && !usesHTTP"
        class="caption"
      >
        {{ t('runners.caFileHelp') }}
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
      <p
        v-if="installDoc?.version"
        class="caption"
      >
        {{ installDoc.version }} · {{ installDoc.channel }}
      </p>
      <p
        v-if="installLoadError"
        class="alert"
        role="alert"
      >
        {{ installLoadError }}
      </p>
      <p
        v-else-if="selectedMethod && !selectedMethod.available"
        class="alert"
        role="status"
      >
        {{ t(`distribution.method.${selectedMethod.reason || 'unverified'}`) }}
      </p>
      <div
        v-if="selectedText"
        class="code-copy"
      >
        <pre>{{ selectedText }}</pre>
        <button
          type="button"
          class="icon-button"
          :title="t('redesign.copy')"
          :aria-label="t('redesign.copy')"
          @click="copy(selectedText)"
        >
          <AppIcon name="copy" />
        </button>
      </div>
      <p class="caption">
        {{ t('runners.registrationCommand') }}
      </p>
      <div class="code-copy">
        <pre>{{ enrollment.install.cli }}</pre>
        <button
          type="button"
          class="icon-button"
          :title="t('redesign.copy')"
          :aria-label="t('redesign.copy')"
          @click="copy(enrollment.install.cli)"
        >
          <AppIcon name="copy" />
        </button>
      </div>
      <div class="wizard-footer">
        <AppButton
          variant="secondary"
          :disabled="pending !== ''"
          @click="step = 'runnerToken'"
        >
          {{ t('runners.back') }}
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
        {{ t(verifyLabel) }}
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
