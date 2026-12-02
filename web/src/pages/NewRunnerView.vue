<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { createRunner, regenerateEnrollment, runnerAction, type Enrollment } from '../api/runners'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const organizationID = ref('')
const name = ref('')
const tags = ref('')
const concurrency = ref(1)
const isProtected = ref(false)
const pending = ref('')
const error = ref('')
const enrollment = ref<Enrollment | null>(null)
const confirmRevoke = ref(false)

onMounted(async () => {
  const listed = await listOrganizations()
  if (listed.status === 200 && Array.isArray(listed.body?.items)) {
    organizations.value = listed.body.items
    if (organizations.value[0]) organizationID.value = organizations.value[0].id
  } else {
    error.value = errorText(apiCode(listed.body) || 'unknown')
  }
})

async function generate() {
  if (pending.value || !organizationID.value || !name.value.trim()) return
  pending.value = 'generate'
  error.value = ''
  try {
    const result = await createRunner(csrf.value, organizationID.value, {
      name: name.value.trim(),
      tags: tags.value.split(',').map((tag) => tag.trim()).filter(Boolean),
      concurrency: concurrency.value,
      protected: isProtected.value,
    })
    if (result.status === 201 && result.body?.enrollment_token) {
      enrollment.value = result.body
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
  try {
    const result = await regenerateEnrollment(csrf.value, enrollment.value.runner.id)
    if (result.status === 201 && result.body?.enrollment_token && enrollment.value) {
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
  confirmRevoke.value = false
  try {
    const result = await runnerAction(csrf.value, enrollment.value.runner.id, 'revoke')
    if (result.status === 204) {
      enrollment.value = null
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}
</script>

<template>
  <AuthGate>
    <section :aria-busy="pending !== ''">
      <header class="page-head">
        <div>
          <h1>{{ t('runners.newTitle') }}</h1>
          <p class="summary">
            {{ t('runners.newSummary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <form
        v-if="!enrollment"
        class="form"
        @submit.prevent="generate"
      >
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
              v-for="organization in organizations"
              :key="organization.id"
              :value="organization.id"
            >
              {{ organization.name }}
            </option>
          </select>
        </label>
        <label
          class="field"
          for="new-runner-name"
        >
          <span>{{ t('runners.name') }}</span>
          <input
            id="new-runner-name"
            v-model="name"
            required
            maxlength="80"
          >
        </label>
        <label
          class="field"
          for="new-runner-tags"
        >
          <span>{{ t('runners.tags') }}</span>
          <input
            id="new-runner-tags"
            v-model="tags"
            placeholder="linux, docker"
          >
        </label>
        <label
          class="field"
          for="new-runner-slots"
        >
          <span>{{ t('runners.slots') }}</span>
          <input
            id="new-runner-slots"
            v-model.number="concurrency"
            type="number"
            min="1"
            max="20"
          >
        </label>
        <label class="check">
          <input
            v-model="isProtected"
            type="checkbox"
          >
          <span>{{ t('runners.protected') }}</span>
        </label>
        <AppButton
          type="submit"
          :pending="pending === 'generate'"
        >
          {{ t('runners.generate') }}
        </AppButton>
      </form>
      <div v-else>
        <p
          class="alert"
          role="status"
        >
          {{ t('runners.tokenOnce') }}
        </p>
        <p id="enrollment-token">
          <code>{{ enrollment.enrollment_token }}</code>
        </p>
        <h2>{{ t('runners.install') }}</h2>
        <pre>{{ enrollment.install.cli }}</pre>
        <pre>{{ enrollment.install.systemd }}</pre>
        <pre>{{ enrollment.install.compose }}</pre>
        <div class="row-actions">
          <AppButton
            variant="secondary"
            :pending="pending === 'regenerate'"
            @click="regenerate"
          >
            {{ t('runners.regenerate') }}
          </AppButton>
          <AppButton
            variant="danger"
            @click="confirmRevoke = true"
          >
            {{ t('runners.revoke') }}
          </AppButton>
        </div>
      </div>
      <AppModal
        :open="confirmRevoke"
        :title="t('runners.revokeTitle')"
        :description="t('runners.revokeBody')"
        @update:open="confirmRevoke = $event"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmRevoke = false"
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
    </section>
  </AuthGate>
</template>
