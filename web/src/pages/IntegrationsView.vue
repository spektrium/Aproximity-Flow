<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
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
watch(organizationID, () => { error.value = ''; void refresh() })
const items = ref<GitIntegration[]>([])
const pending = ref('')
const error = ref('')
const loaded = ref(false)
const loading = ref(false)
const confirmID = ref('')
let request = 0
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
  try {
    const listed = await listOrganizations()
    if (listed.status !== 200 || !Array.isArray(listed.body?.items)) {
      error.value = errorText(apiCode(listed.body) || 'unknown')
      return
    }
    organizations.value = listed.body.items
    if (!organizationID.value && organizations.value.length === 1) organizationID.value = organizations.value[0].id
    await refresh()
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
}

async function refresh() {
  const current = ++request
  const id = organizationID.value
  items.value = []
  loading.value = Boolean(id)
  if (!id) return
  try {
    const result = await listIntegrations(id)
    if (current !== request) return
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
    } else error.value ||= errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current === request) error.value ||= errorText('network')
  } finally {
    if (current === request) loading.value = false
  }
}

async function act(id: string, action: 'test' | 'sync' | 'disable') {
  if (pending.value) return
  error.value = ''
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
    <section
      class="admin-page"
      :aria-busy="!loaded || loading || pending !== ''"
    >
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
          to="/integrations/new"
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
      <p v-else-if="!loaded || loading">
        {{ t('git.loading') }}
      </p>
      <label
        v-if="enabled && organizations.length > 1"
        class="field admin-filter"
        for="git-org"
      >
        <span>{{ t('git.organization') }}</span>
        <AppSelect
          id="git-org"
          v-model="organizationID"
          :label="t('git.organization')"
          :disabled="pending !== ''"
          :options="[
            { value: '', label: t('ux05.chooseOrganization') },
            ...organizations.map(organization => ({ value: organization.id, label: organization.name })),
          ]"
        />
      </label>
      <p
        v-if="enabled && loaded && organizations.length > 1 && !organizationID"
        class="summary"
      >
        {{ t('ux05.chooseOrgToContinue') }}
      </p>
      <p
        v-else-if="enabled && loaded && !loading && organizationID && !items.length && !error"
        class="summary"
      >
        {{ t('git.empty') }}
      </p>
      <div
        v-if="enabled && items.length"
        class="table-wrap panel integrations-table"
      >
        <table>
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
              <td>
                <div class="row-actions">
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
                  <RouterLink
                    class="btn"
                    data-variant="secondary"
                    :to="`/integrations/${item.id}/deliveries`"
                  >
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
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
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
