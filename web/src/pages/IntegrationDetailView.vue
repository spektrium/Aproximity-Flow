<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import GitSourceSwitch from '../components/GitSourceSwitch.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode, listOrganizations, type Organization } from '../api/identity'
import { deleteIntegration, disableIntegration, getIntegration, listBindings, repairWebhook, rotateWebhook, syncIntegration, testIntegration, type GitBinding, type GitIntegration } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const item = ref<GitIntegration | null>(null)
const bindings = ref<GitBinding[]>([])
const organizations = ref<Organization[]>([])
const error = ref('')
const loaded = ref(false)
const pending = ref('')
const secret = ref('')
const confirm = ref('')
const switching = ref<GitBinding>()
const switched = ref('')
const cleanup = ref(false)

function switchedSource(required: boolean, target: string) {
  switching.value = undefined
  cleanup.value = required
  switched.value = target
  void load()
}
const id = computed(() => String(route.params.id))
const manageable = computed(() => {
  const organization = organizations.value.find((entry) => entry.id === item.value?.organization_id)
  return organization?.role === 'owner' || organization?.role === 'admin'
})

let loadRequest = 0
let generation = 0
onUnmounted(() => {
  generation++
  loadRequest++
  secret.value = ''
})
watch(id, () => {
  switching.value = undefined
  switched.value = ''
  generation++
  pending.value = ''
  organizations.value = []
  item.value = null
  bindings.value = []
  secret.value = ''
  confirm.value = ''
  loaded.value = false
  void load()
}, { immediate: true })

async function load() {
  const request = ++loadRequest
  error.value = ''
  try {
    const [integration, bound, orgs] = await Promise.all([getIntegration(id.value), listBindings(id.value), listOrganizations()])
    if (request !== loadRequest) return
    if (orgs.status === 200 && Array.isArray(orgs.body?.items)) organizations.value = orgs.body.items
    if (integration.status !== 200 || !integration.body?.id) {
      error.value = errorText(apiCode(integration.body) || 'unknown')
      return
    }
    item.value = integration.body
    if (bound.status === 200 && Array.isArray(bound.body?.items)) bindings.value = bound.body.items
    else error.value = errorText(apiCode(bound.body) || 'unknown')
  } catch {
    if (request === loadRequest) error.value = errorText('network')
  } finally {
    if (request === loadRequest) loaded.value = true
  }
}

async function act(action: 'test' | 'sync' | 'disable' | 'repair' | 'rotate' | 'delete') {
  if (pending.value || !item.value || !manageable.value) return
  const current = generation
  if (action === 'rotate') secret.value = ''
  pending.value = action
  error.value = ''
  try {
    const result = action === 'test' ? await testIntegration(csrf.value, item.value.id)
      : action === 'sync' ? await syncIntegration(csrf.value, item.value.id)
        : action === 'disable' ? await disableIntegration(csrf.value, item.value.id)
          : action === 'repair' ? await repairWebhook(csrf.value, item.value.id)
            : action === 'rotate' ? await rotateWebhook(csrf.value, item.value.id)
              : await deleteIntegration(csrf.value, item.value.id, true)
    if (current !== generation) return
    confirm.value = ''
    if (result.status !== 200 && result.status !== 204) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    let repairRequired = false
    if (action === 'rotate' && result.status === 200) {
      const body = result.body as { webhook_secret?: string; repair_required?: boolean }
      repairRequired = !!body.repair_required
      if (body.webhook_secret) secret.value = body.webhook_secret
    }
    if (action === 'delete' && result.status === 204) item.value = null
    else await load()
    if (current === generation && repairRequired) error.value = errorText('webhook_repair_required')
  } catch {
    if (current === generation) error.value = errorText('network')
  } finally {
    if (current === generation) pending.value = ''
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="pending !== ''"
    >
      <header class="page-head">
        <div>
          <p class="caption">
            <RouterLink to="/integrations">{{ t('git.back') }}</RouterLink>
          </p>
          <h1>{{ item?.name || t('git.title') }}</h1>
          <p class="summary">
            {{ t('git.detailSummary') }}
          </p>
        </div>
        <div
          v-if="item && manageable"
          class="row-actions"
        >
          <AppButton
            variant="secondary"
            :pending="pending === 'test'"
            :disabled="pending !== ''"
            @click="act('test')"
          >
            {{ t('git.test') }}
          </AppButton>
          <AppButton
            variant="secondary"
            :pending="pending === 'sync'"
            :disabled="pending !== ''"
            @click="act('sync')"
          >
            {{ t('git.sync') }}
          </AppButton>
          <RouterLink
            class="btn"
            :to="{ name: 'project-import', query: { integration: item.id, organization: item.organization_id } }"
          >{{ t('git.import') }}</RouterLink>
        </div>
      </header>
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
      <p
        v-else-if="!item"
        class="summary"
      >
        {{ t('git.missing') }}
      </p>
      <div
        v-else
        class="admin-grid"
      >
        <article class="card">
          <h2>{{ item.provider }}</h2>
          <p>
            <span
              class="badge"
              :data-tone="item.status === 'active' ? 'success' : 'canceled'"
            >{{ item.status === 'active' ? t('git.active') : t('git.disabled') }}</span>
          </p>
          <p class="mono">
            {{ item.base_url }}
          </p>
          <p>{{ t('git.authType') }}: {{ item.auth_type }}</p>
          <p v-if="item.identity">
            {{ t('git.identity') }}: {{ item.identity }}
          </p>
          <p v-if="item.provider_version">
            {{ t('git.version') }}: {{ item.provider_version }}
          </p>
          <p>{{ t('git.repos') }}: {{ item.repo_count }}</p>
          <p v-if="item.last_success_at">
            {{ t('git.lastSuccess') }}: {{ item.last_success_at }}
          </p>
          <p v-if="item.last_sync_at">
            {{ t('git.lastSync') }}: {{ item.last_sync_at }}
          </p>
          <p
            v-if="item.last_error"
            class="alert"
            role="status"
          >
            {{ item.last_error }}
          </p>
          <p>{{ t('git.capabilities') }}: {{ item.capabilities.join(', ') || t('git.noCapabilities') }}</p>
        </article>
        <article class="card">
          <h2>{{ t('git.webhook') }}</h2>
          <p class="summary">
            {{ t('git.webhookHelp') }}
          </p>
          <p
            v-if="item.webhook_url"
            class="mono"
          >
            {{ item.webhook_url }}
          </p>
          <p
            v-if="secret"
            class="alert"
            role="status"
          >
            {{ secret }}
          </p>
          <div
            v-if="manageable"
            class="row-actions"
          >
            <AppButton
              variant="secondary"
              :pending="pending === 'repair'"
              :disabled="pending !== ''"
              @click="act('repair')"
            >
              {{ t('git.repair') }}
            </AppButton>
            <AppButton
              variant="secondary"
              :pending="pending === 'rotate'"
              :disabled="pending !== ''"
              @click="act('rotate')"
            >
              {{ t('git.rotateSecret') }}
            </AppButton>
            <AppButton
              variant="danger"
              :disabled="pending !== ''"
              @click="confirm = 'delete'"
            >
              {{ t('git.remove') }}
            </AppButton>
          </div>
        </article>
      </div>
      <p
        v-if="switched"
        role="status"
        :class="cleanup ? 'alert' : 'state-ok'"
      >
        {{ t(cleanup ? 'git.cleanupSource' : 'git.switched') }}
        <RouterLink :to="{ name: 'integration-detail', params: { id: switched } }">{{ t('git.openSource') }}</RouterLink>
      </p>
      <GitSourceSwitch
        v-if="switching && item && manageable"
        :key="switching.id"
        :binding="switching"
        :source="item"
        @close="switching = undefined"
        @done="switchedSource"
      />
      <div
        v-if="bindings.length"
        class="table-wrap"
      >
        <table>
          <thead>
            <tr>
              <th>{{ t('git.name') }}</th>
              <th>{{ t('git.binding') }}</th>
              <th>{{ t('git.webhook') }}</th>
              <th>{{ t('git.pipelineFile') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="binding in bindings"
              :key="binding.id"
            >
              <td>{{ binding.full_name || binding.name }}</td>
              <td>
                {{ binding.reserved ? t('git.reservedSource') : binding.binding }}
                <AppButton
                  v-if="manageable && binding.project_id && !binding.archived && !binding.removed_at && item?.status === 'active' && (item.provider !== 'github' || binding.return_integration_id)"
                  size="sm"
                  variant="secondary"
                  :disabled="!!pending"
                  @click="switching = binding"
                >
                  {{ t(item.provider === 'github' ? 'git.returnSource' : 'git.changeSource') }}
                </AppButton><span v-if="binding.removed_at"> · {{ t('git.removed') }}</span><span v-if="binding.archived"> · {{ t('git.archived') }}</span>
              </td>
              <td>
                <code
                  v-if="binding.webhook_url"
                  class="source-hook"
                >{{ binding.webhook_url }}</code>
                {{ binding.hook_status || t('git.hookMissing') }}<span v-if="binding.hook_error"> · {{ binding.hook_error }}</span>
              </td>
              <td>{{ binding.pipeline_path || t('git.noPipeline') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <AppModal
        :open="confirm === 'delete'"
        :title="t('git.removeTitle')"
        :description="t('git.removeBody')"
        @update:open="confirm = $event ? confirm : ''"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirm = ''"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :pending="pending === 'delete'"
            @click="act('delete')"
          >
            {{ t('git.remove') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>

<style scoped>
.source-hook { display: block; max-width: 32ch; white-space: normal; overflow-wrap: anywhere; }
</style>
