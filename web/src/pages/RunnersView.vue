<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { listRunners, runnerAction, type RunnerRecord } from '../api/runners'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const organizationID = ref('')
const runners = ref<RunnerRecord[]>([])
const pending = ref('')
const error = ref('')
const confirmID = ref('')
const confirmAction = ref<'revoke' | 'drain'>('revoke')
const manageable = () => {
  const organization = organizations.value.find((item) => item.id === organizationID.value)
  return organization?.role === 'owner' || organization?.role === 'admin'
}

onMounted(() => {
  void load()
})

async function load() {
  error.value = ''
  const listed = await listOrganizations()
  if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
    error.value = errorText(apiCode(listed.body) || 'unknown')
    return
  }
  organizations.value = listed.body.items
  if (!organizationID.value && organizations.value[0]) organizationID.value = organizations.value[0].id
  await refresh()
}

async function refresh() {
  if (!organizationID.value) {
    runners.value = []
    return
  }
  const result = await listRunners(organizationID.value)
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    runners.value = result.body.items
    return
  }
  error.value = errorText(apiCode(result.body) || 'unknown')
}

async function act(id: string, action: 'pause' | 'resume' | 'drain' | 'revoke') {
  if (pending.value) return
  pending.value = id
  confirmID.value = ''
  try {
    const result = await runnerAction(csrf.value, id, action)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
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
          <h1>{{ t('runners.title') }}</h1>
          <p class="summary">
            {{ t('runners.summary') }}
          </p>
        </div>
        <router-link
          class="btn"
          to="/runners/new"
        >
          {{ t('runners.new') }}
        </router-link>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <label
        v-if="organizations.length"
        class="field"
        for="runner-org"
      >
        <span>{{ t('runners.organization') }}</span>
        <select
          id="runner-org"
          v-model="organizationID"
          @change="refresh"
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
      <p class="caption">
        {{ t('runners.counts', { online: runners.filter((runner) => runner.status === 'online').length, total: runners.length }) }}
      </p>
      <p
        v-if="runners.length === 0"
        class="summary"
      >
        {{ t('runners.empty') }}
      </p>
      <div
        v-else
        class="table-wrap panel"
      >
        <table>
          <thead>
            <tr>
              <th>{{ t('runners.name') }}</th>
              <th>{{ t('engine.status') }}</th>
              <th>{{ t('runners.tags') }}</th>
              <th>{{ t('runners.protected') }}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="runner in runners"
              :key="runner.id"
            >
              <td>
                <strong>{{ runner.name }}</strong>
                <p class="caption">
                  {{ runner.executor }}
                </p>
              </td>
              <td>
                <StatusBadge :status="runner.status" />
                <span
                  v-if="runner.draining"
                  class="caption"
                >
                  · {{ t('runners.draining') }}
                </span>
              </td>
              <td>{{ runner.tags.join(', ') || t('runners.anyTag') }}</td>
              <td>{{ runner.protected ? t('runners.protected') : t('runners.unprotected') }}</td>
              <td>
                <div class="row-actions">
                  <AppButton
                    v-if="runner.status === 'online'"
                    variant="secondary"
                    :disabled="!manageable()"
                    :pending="pending === runner.id"
                    @click="act(runner.id, 'pause')"
                  >
                    {{ t('runners.pause') }}
                  </AppButton>
                  <AppButton
                    v-if="runner.status === 'paused' || runner.status === 'offline'"
                    variant="secondary"
                    :disabled="!manageable()"
                    :pending="pending === runner.id"
                    @click="act(runner.id, 'resume')"
                  >
                    {{ t('runners.resume') }}
                  </AppButton>
                  <AppButton
                    v-if="runner.status === 'online' && !runner.draining"
                    variant="secondary"
                    :disabled="!manageable()"
                    @click="confirmAction = 'drain'; confirmID = runner.id"
                  >
                    {{ t('runners.drain') }}
                  </AppButton>
                  <AppButton
                    v-if="runner.status !== 'revoked'"
                    variant="danger"
                    :disabled="!manageable()"
                    @click="confirmAction = 'revoke'; confirmID = runner.id"
                  >
                    {{ t('runners.revoke') }}
                  </AppButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <AppModal
        :open="confirmID !== ''"
        :title="t(`runners.${confirmAction}Title`)"
        :description="t(`runners.${confirmAction}Body`)"
        @update:open="confirmID = $event ? confirmID : ''"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirmID = ''"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending !== ''"
            @click="act(confirmID, confirmAction)"
          >
            {{ t(`runners.${confirmAction}`) }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
