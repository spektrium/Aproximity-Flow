<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { disableIntegration, listIntegrations, syncIntegration, testIntegration, type GitIntegration } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useSystemStore } from '../stores/system'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const system = useSystemStore()
const { csrf } = storeToRefs(session)
const organizations = ref<Organization[]>([])
const organizationID = ref('')
const items = ref<GitIntegration[]>([])
const pending = ref('')
const error = ref('')
const loaded = ref(false)
const confirmID = ref('')
const enabled = computed(() => system.features.find((feature) => feature.id === 'integrations')?.enabled === true)
const manageable = () => {
  const organization = organizations.value.find((item) => item.id === organizationID.value)
  return organization?.role === 'owner' || organization?.role === 'admin'
}

onMounted(() => {
  void system.load()
  void load()
})

async function load() {
  error.value = ''
  const listed = await listOrganizations()
  loaded.value = true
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
    items.value = []
    return
  }
  const result = await listIntegrations(organizationID.value)
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    items.value = result.body.items
    return
  }
  error.value = errorText(apiCode(result.body) || 'unknown')
}

async function act(id: string, action: 'test' | 'sync' | 'disable') {
  if (pending.value) return
  pending.value = id + action
  confirmID.value = ''
  try {
    const result = action === 'test'
      ? await testIntegration(csrf.value, id)
      : action === 'sync'
        ? await syncIntegration(csrf.value, id)
        : await disableIntegration(csrf.value, id)
    if (result.status !== 200 && result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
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
          <h1>{{ t('git.title') }}</h1>
          <p class="summary">
            {{ t('git.summary') }}
          </p>
        </div>
        <RouterLink
          v-if="enabled && manageable()"
          class="btn"
          to="/admin/integrations/new"
        >
          {{ t('git.add') }}
        </RouterLink>
      </header>
      <p
        v-if="!enabled && system.features.length"
        class="summary"
      >
        {{ t('unavailable.capability') }}
      </p>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p v-else-if="!loaded">
        {{ t('git.loading') }}
      </p>
      <label
        v-if="enabled && organizations.length"
        class="field"
        for="git-org"
      >
        <span>{{ t('git.organization') }}</span>
        <select
          id="git-org"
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
      <p
        v-if="enabled && loaded && !items.length && !error"
        class="summary"
      >
        {{ t('git.empty') }}
      </p>
      <table v-if="enabled && items.length">
        <thead>
          <tr>
            <th>{{ t('git.name') }}</th>
            <th>{{ t('git.provider') }}</th>
            <th>{{ t('git.url') }}</th>
            <th>{{ t('git.repos') }}</th>
            <th>{{ t('git.status') }}</th>
            <th>{{ t('git.lastError') }}</th>
            <th>{{ t('git.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in items"
            :key="item.id"
          >
            <td><RouterLink :to="{ name: 'integration-detail', params: { id: item.id } }">{{ item.name }}</RouterLink></td>
            <td>{{ item.provider }}</td>
            <td class="mono">
              {{ item.base_url }}
            </td>
            <td>{{ item.repo_count }}</td>
            <td>
              <span
                class="badge"
                :data-tone="item.status === 'active' ? 'success' : 'canceled'"
              >{{ item.status === 'active' ? t('git.active') : t('git.disabled') }}</span>
            </td>
            <td>{{ item.last_error || '—' }}</td>
            <td class="row-actions">
              <AppButton
                v-if="manageable()"
                variant="secondary"
                :pending="pending === item.id + 'test'"
                :disabled="pending !== ''"
                @click="act(item.id, 'test')"
              >
                {{ t('git.test') }}
              </AppButton>
              <AppButton
                v-if="manageable() && item.status === 'active'"
                variant="secondary"
                :pending="pending === item.id + 'sync'"
                :disabled="pending !== ''"
                @click="act(item.id, 'sync')"
              >
                {{ t('git.sync') }}
              </AppButton>
              <RouterLink :to="`/admin/integrations/${item.id}/deliveries`">
                {{ t('git.deliveries') }}
              </RouterLink>
              <AppButton
                v-if="manageable() && item.status === 'active'"
                variant="danger"
                :disabled="pending !== ''"
                @click="confirmID = item.id"
              >
                {{ t('git.disable') }}
              </AppButton>
            </td>
          </tr>
        </tbody>
      </table>
      <AppModal
        :open="confirmID !== ''"
        :title="t('git.disableTitle')"
        :description="t('git.disableBody')"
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
            :pending="pending.endsWith('disable')"
            @click="act(confirmID, 'disable')"
          >
            {{ t('git.disable') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
