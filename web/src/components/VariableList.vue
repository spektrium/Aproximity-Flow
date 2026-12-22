<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ActionMenu from './ActionMenu.vue'
import AppButton from './AppButton.vue'
import AppIcon from './AppIcon.vue'
import AppModal from './AppModal.vue'
import VariableDrawer from './VariableDrawer.vue'
import { APIClientError } from '../api/client'
import { apiCode } from '../api/identity'
import { deleteVariable, listVariables, type ProjectVariable } from '../api/variables'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'

const props = defineProps<{ projectId: string; secret: boolean; writable: boolean; pageHeading?: boolean }>()
const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const toasts = useToasts()
const items = ref<ProjectVariable[]>([])
const query = ref('')
const loading = ref(true)
const error = ref('')
const removeItem = ref<ProjectVariable | null>(null)
const removing = ref(false)
const removeError = ref('')
const removeFocus = ref<HTMLElement | null>(null)
const searchInput = ref<HTMLInputElement | null>(null)
const drawerMode = ref<'create' | 'edit' | 'replace' | 'view'>('create')
const drawerOpen = ref(false)
const activeItem = ref<ProjectVariable | null>(null)
const returnFocus = ref<HTMLElement | null>(null)

const shown = computed(() => {
  const match = query.value.trim().toLowerCase()
  return items.value.filter(item => item.name.toLowerCase().includes(match) || item.description.toLowerCase().includes(match))
})
function access(item: ProjectVariable) {
  if (!props.secret) return t('variables.allJobs')
  const refs = item.policy?.protected_refs_only ?? true
  const runners = item.policy?.protected_runners_only ?? true
  return t(refs && runners ? 'variables.protectedAccess' : refs ? 'variables.protectedRefs' : runners ? 'variables.protectedRunners' : 'variables.verifiedRuns')
}

function delivery(item: ProjectVariable) {
  return t(!props.secret ? 'variables.typeVariable' : item.delivery === 'file' ? 'variables.deliveryFile' : 'variables.deliveryEnv')
}

function environmentScope(item: ProjectVariable) {
  return item.policy?.environments.length ? t('variables.environmentCount', { count: item.policy.environments.length }) : t('variables.allEnvironments')
}
const removeAction = computed(() => [{ id: 'remove', label: t('variables.remove'), icon: 'trash' }])
let listRequest = 0

watch(() => [props.projectId, props.secret], () => {
  items.value = []
  query.value = ''
  drawerOpen.value = false
  removeItem.value = null
  void refresh()
}, { immediate: true })

async function refresh() {
  const request = ++listRequest
  loading.value = true
  error.value = ''
  try {
    const result = await listVariables(props.projectId)
    if (request !== listRequest) return
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items.filter(item => ((item.kind ?? (item.protected ? 'secret' : 'variable')) === 'secret') === props.secret)
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch (failure) {
    if (request === listRequest) error.value = errorText(failure instanceof APIClientError ? failure.code : 'unknown')
  } finally {
    if (request === listRequest) loading.value = false
  }
}

function openDrawer(mode: typeof drawerMode.value, item: ProjectVariable | null, event: MouseEvent) {
  drawerMode.value = mode
  activeItem.value = item
  returnFocus.value = event.currentTarget as HTMLElement
  drawerOpen.value = true
}

function save(item: ProjectVariable) {
  toasts.push('success', t('redesign.actionDone'))
  if (items.value.some(current => current.id === item.id)) {
    items.value = items.value.map(current => current.id === item.id ? item : current)
  } else {
    items.value = [...items.value, item]
  }
  items.value.sort((left, right) => left.name.localeCompare(right.name))
  if (!shown.value.some(current => current.id === item.id)) {
    returnFocus.value = searchInput.value
  }
  drawerOpen.value = false
  activeItem.value = null
}

async function remove() {
  if (removing.value || !props.writable || !removeItem.value) return
  const id = removeItem.value.id
  const projectId = props.projectId
  removing.value = true
  removeError.value = ''
  try {
    const result = await deleteVariable(session.csrf, projectId, id)
    if (projectId !== props.projectId) return
    if (result.status !== 204) {
      removeError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    items.value = items.value.filter(item => item.id !== id)
    toasts.push('success', t('redesign.actionDone'))
    removeFocus.value = searchInput.value
    removeItem.value = null
  } catch (failure) {
    removeError.value = errorText(failure instanceof APIClientError ? failure.code : 'unknown')
  } finally {
    removing.value = false
  }
}
</script>

<template>
  <section
    class="variable-list"
    :aria-busy="loading"
  >
    <header class="variable-list-header">
      <div>
        <component :is="pageHeading ? 'h1' : 'h2'">
          {{ t(secret ? 'variables.secrets' : 'variables.title') }}
        </component>
        <p class="summary">
          {{ t(secret ? 'variables.secretSummary' : 'variables.summary') }}
        </p>
      </div>
      <AppButton
        v-if="writable"
        :disabled="loading || !!error"
        @click="openDrawer('create', null, $event)"
      >
        {{ t(secret ? 'variables.createSecret' : 'variables.createVariable') }}
      </AppButton>
    </header>

    <div class="variable-list-toolbar">
      <div class="variable-search">
        <AppIcon name="search" />
        <input
          ref="searchInput"
          v-model="query"
          type="search"
          :aria-label="t('variables.search')"
          :placeholder="t('variables.search')"
        >
      </div>
      <span
        v-if="!loading && !error"
        class="caption"
        aria-live="polite"
      >{{ t('variables.count', { shown: shown.length, total: items.length }) }}</span>
    </div>

    <p
      v-if="loading"
      class="empty-state summary"
      role="status"
    >
      {{ t('git.loading') }}
    </p>
    <div
      v-else-if="error"
      class="empty-state"
    >
      <p
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <AppButton
        variant="secondary"
        @click="refresh"
      >
        {{ t('variables.retry') }}
      </AppButton>
    </div>
    <p
      v-else-if="items.length === 0"
      class="empty-state summary"
    >
      {{ t(secret ? 'variables.noSecrets' : 'variables.empty') }}
    </p>
    <p
      v-else-if="shown.length === 0"
      class="empty-state summary"
    >
      {{ t('variables.noResults') }}
    </p>
    <div
      v-else
      class="table-wrap"
    >
      <table class="variable-table">
        <thead>
          <tr>
            <th scope="col">
              {{ t('variables.name') }}
            </th>
            <th
              scope="col"
              class="variable-extra"
            >
              {{ t('variables.description') }}
            </th>
            <th
              scope="col"
              class="variable-value"
            >
              {{ t('variables.value') }}
            </th>
            <th
              scope="col"
              class="variable-extra variable-type"
            >
              {{ t('variables.type') }}
            </th>
            <th
              scope="col"
              class="variable-extra"
            >
              {{ t('variables.environment') }}
            </th>
            <th
              scope="col"
              class="variable-extra"
            >
              {{ t('variables.access') }}
            </th>
            <th
              v-if="writable"
              scope="col"
              class="variable-actions"
            >
              {{ t('variables.actions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in shown"
            :key="item.id"
          >
            <th scope="row">
              <span
                class="variable-cell mono"
                :title="item.name"
              >{{ item.name }}</span>
              <span
                class="variable-compact caption variable-cell variable-type-text"
                :title="item.description"
              >{{ item.description || access(item) }}<template v-if="secret"> · {{ item.source === 'external' ? t('variables.externalHeld') : t(item.has_value ? 'variables.hidden' : 'variables.noValue') }}</template></span>
            </th>
            <td class="variable-extra">
              <span
                class="variable-cell"
                :title="item.description"
              >{{ item.description || '—' }}</span>
            </td>
            <td class="variable-value">
              <span
                v-if="secret"
                class="variable-cell variable-type-text caption"
              >{{ item.source === 'external' ? t('variables.externalHeld') : t(item.has_value ? 'variables.hidden' : 'variables.noValue') }}</span>
              <button
                v-else
                type="button"
                class="variable-value-button variable-cell mono"
                :aria-label="t('variables.viewValue', { name: item.name })"
                :title="t('variables.viewValue', { name: item.name })"
                @click="openDrawer('view', item, $event)"
              >
                {{ item.value }}
              </button>
            </td>
            <td class="variable-extra">
              <span
                class="variable-cell variable-type-text"
                :title="`${delivery(item)} · ${t(item.source === 'external' ? 'variables.sourceExternal' : 'variables.sourceBuiltin')}`"
              >{{ delivery(item) }} · {{ t(item.source === 'external' ? 'variables.sourceExternal' : 'variables.sourceBuiltin') }}</span>
            </td>
            <td class="variable-extra">
              <span
                class="variable-cell"
                :title="environmentScope(item)"
              >{{ environmentScope(item) }}</span>
            </td>
            <td class="variable-extra">
              <span
                class="variable-cell variable-type-text"
                :title="access(item)"
              >{{ access(item) }}</span>
            </td>
            <td
              v-if="writable"
              class="variable-actions"
            >
              <div @focusin="removeFocus = $event.target as HTMLElement">
                <button
                  type="button"
                  class="icon-button"
                  :aria-label="t('variables.editItem', { name: item.name })"
                  :title="t('variables.editItem', { name: item.name })"
                  @click="openDrawer('edit', item, $event)"
                >
                  <AppIcon name="edit" />
                </button>
                <button
                  v-if="item.source !== 'external'"
                  type="button"
                  class="icon-button"
                  :aria-label="t('variables.replaceItem', { name: item.name })"
                  :title="t('variables.replaceItem', { name: item.name })"
                  @click="openDrawer('replace', item, $event)"
                >
                  <AppIcon name="switch" />
                </button>
                <ActionMenu
                  :label="t('variables.itemActions', { name: item.name })"
                  :items="removeAction"
                  @select="removeItem = item; removeError = ''"
                />
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <VariableDrawer
      :open="drawerOpen"
      :mode="drawerMode"
      :item="activeItem"
      :project-id="projectId"
      :secret="secret"
      :return-focus="returnFocus"
      @close="drawerOpen = false"
      @saved="save"
    />
    <AppModal
      :open="removeItem !== null"
      :title="t('variables.removeTitle', { name: removeItem?.name })"
      :description="t('variables.removeBody')"
      :return-focus="removeFocus"
      @update:open="!removing && (removeItem = null)"
    >
      <p
        v-if="removeError"
        class="alert"
        role="alert"
      >
        {{ removeError }}
      </p>
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          :disabled="removing"
          @click="removeItem = null"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :pending="removing"
          @click="remove"
        >
          {{ t('variables.remove') }}
        </AppButton>
      </div>
    </AppModal>
  </section>
</template>

<style scoped>
.variable-list { container-type: inline-size; min-width: 0; }
.variable-list-header, .variable-list-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 12px;
}
.variable-list-header :is(h1, h2) { margin: 0 0 4px; font-size: 17px; }
.variable-list-header h1 { font-size: 23px; }
.variable-list-header .summary { margin: 0; }
.variable-list-toolbar { margin-block: 16px 10px; align-items: center; }
.variable-search { display: flex; align-items: center; gap: 8px; width: min(320px, 100%); color: var(--af-muted); }
.variable-search input {
  flex: 1;
  min-width: 0;
  min-height: 36px;
  padding: 6px 10px;
  color: var(--af-text);
  background: var(--af-surface);
  border: 1px solid var(--af-border);
  border-radius: 8px;
}

.variable-table { width: 100%; table-layout: fixed; border-collapse: collapse; font-size: 13px; }
.variable-table :is(th, td) { padding: 4px 8px; text-align: left; height: 44px; border-bottom: 1px solid var(--af-border); }
.variable-table thead th { background: var(--af-subtle); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.variable-table thead th:first-child { width: 18%; }
.variable-table .variable-type { width: 22%; }
.variable-table .variable-actions { width: 110px; text-align: right; }
.variable-actions > div { display: flex; justify-content: flex-end; gap: 2px; }
.variable-cell { display: block; min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.variable-type-text { white-space: normal; overflow-wrap: break-word; }
.variable-value-button { width: 100%; color: var(--af-primary); text-align: left; background: none; border: 0; padding: 3px 0; cursor: pointer; }
.variable-value-button:hover { text-decoration: underline; }
.variable-table .variable-compact { display: none; }

@container (max-width: 680px) {
  .variable-table .variable-extra { display: none; }
  .variable-table .variable-value { display: none; }
  .variable-table thead th:first-child { width: auto; }
  .variable-table .variable-compact { display: block; font-weight: normal; }
  .variable-table .variable-cell.mono { white-space: normal; overflow-wrap: anywhere; }
}
</style>
