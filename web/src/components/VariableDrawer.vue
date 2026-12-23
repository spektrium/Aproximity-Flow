<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from './AppButton.vue'
import AppDrawer from './AppDrawer.vue'
import FormField from './FormField.vue'
import { APIClientError } from '../api/client'
import { apiCode } from '../api/identity'
import { listEnvironments, type Environment } from '../api/deployments'
import { createVariable, replaceVariableValue, updateVariable, type ProjectVariable, type SecretDelivery, type VariableMetadata } from '../api/variables'
import { browseMapping, listProjectMappings, validateSecretBinding, type SecretProviderMapping } from '../api/secretProviders'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

type Mode = 'create' | 'edit' | 'replace' | 'view'
const props = defineProps<{
  open: boolean
  mode: Mode
  item: ProjectVariable | null
  projectId: string
  secret: boolean
  returnFocus: HTMLElement | null
}>()
const emit = defineEmits<{ close: []; saved: [ProjectVariable] }>()
const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const name = ref('')
const description = ref('')
const value = ref('')
const delivery = ref<SecretDelivery>('env')
const valueSource = ref<'paste' | 'file'>('paste')
const readingFile = ref(false)
const fileInput = ref<HTMLInputElement>()
const fileName = ref('')
let fileRead = 0
const refsOnly = ref(true)
const runnersOnly = ref(true)
const selectedEnvironments = ref<string[]>([])
const selectedSources = ref<string[]>([])
const secretOrigin = ref<'builtin' | 'external'>('builtin')
const mappings = ref<SecretProviderMapping[]>([])
const mappingID = ref('')
const externalEnvironment = ref('')
const externalPath = ref('/')
const externalKey = ref('')
const catalogKeys = ref<string[]>([])
const mappingStatus = ref<'idle' | 'loading' | 'ready' | 'unavailable'>('idle')
const launchSources = ['manual', 'webhook', 'schedule', 'rerun', 'rollback'] as const
const environments = ref<Environment[]>([])
const environmentStatus = ref<'loading' | 'ready' | 'unavailable'>('unavailable')
const policy = computed(() => ({
  protected_refs_only: refsOnly.value,
  protected_runners_only: runnersOnly.value,
  environments: [...selectedEnvironments.value].sort(),
  sources: [...selectedSources.value].sort(),
}))
const policyChanged = computed(() => props.secret && (
  refsOnly.value !== (props.item?.policy?.protected_refs_only ?? true) ||
  runnersOnly.value !== (props.item?.policy?.protected_runners_only ?? true) ||
  policy.value.environments.join(',') !== [...(props.item?.policy?.environments ?? [])].sort().join(',') ||
  policy.value.sources.join(',') !== [...(props.item?.policy?.sources ?? [])].sort().join(',')
))
const pending = ref(false)
const error = ref('')
const discarding = ref(false)
const keepEditing = ref<InstanceType<typeof AppButton> | null>(null)
let lastFocused: HTMLElement | null = null

const viewOnly = computed(() => props.mode === 'view')
const editingMetadata = computed(() => props.mode === 'create' || props.mode === 'edit')
const editingValue = computed(() => (props.mode === 'create' && secretOrigin.value === 'builtin') || (props.mode === 'replace' && props.item?.source !== 'external'))
const originalValue = computed(() => props.mode === 'replace' && !props.secret ? props.item?.value ?? '' : '')
const dirty = computed(() => name.value !== (props.item?.name ?? '') ||
  description.value !== (props.item?.description ?? '') || value.value !== originalValue.value || policyChanged.value ||
  delivery.value !== (props.item?.delivery ?? 'env') ||
  secretOrigin.value !== (props.item?.source === 'external' ? 'external' : 'builtin'))

const normalized = (text: string) => text.replace(/\r\n?/g, '\n')
const displayValue = computed(() => normalized(value.value))
const characters = computed(() => Array.from(value.value).length)
const lines = computed(() => value.value === '' ? 0 : displayValue.value.split('\n').length)
const bytes = (text: string) => new TextEncoder().encode(text).length
const maxBytes = computed(() => !props.secret ? 4096 : delivery.value === 'file' ? 65536 : 16384)
const fileSecret = computed(() => props.secret && delivery.value === 'file')
const limits = computed(() => t(!props.secret ? 'variables.plainLimits' : delivery.value === 'file' ? 'variables.fileLimits' : 'variables.secretLimits'))

watch(() => props.open, (open, _previous, onCleanup) => {
  valueSource.value = 'paste'
  resetFileRead()
  if (!open) {
    value.value = ''
    return
  }
  name.value = props.item?.name ?? ''
  description.value = props.item?.description ?? ''
  value.value = originalValue.value
  delivery.value = props.item?.delivery ?? 'env'
  refsOnly.value = props.item?.policy?.protected_refs_only ?? true
  runnersOnly.value = props.item?.policy?.protected_runners_only ?? true
  selectedEnvironments.value = [...(props.item?.policy?.environments ?? [])]
  selectedSources.value = [...(props.item?.policy?.sources ?? [])]
  secretOrigin.value = props.item?.source === 'external' ? 'external' : 'builtin'
  mappingID.value = props.item?.mapping_id ?? ''
  externalEnvironment.value = props.item?.external_environment ?? ''
  externalPath.value = props.item?.external_path || '/'
  externalKey.value = props.item?.external_key ?? ''
  catalogKeys.value = []
  mappings.value = []
  mappingStatus.value = 'idle'
  environments.value = []
  if (props.secret && editingMetadata.value) {
    let current = true
    onCleanup(() => { current = false })
    environmentStatus.value = 'loading'
    void listEnvironments(props.projectId).then(result => {
      if (!current) return
      if (result.status === 200) {
        environments.value = result.body.items.filter(item => !item.archived || selectedEnvironments.value.includes(item.id))
        environmentStatus.value = 'ready'
      } else {
        environmentStatus.value = 'unavailable'
      }
    }).catch(() => {
      if (current) environmentStatus.value = 'unavailable'
    })
    mappingStatus.value = 'loading'
    void listProjectMappings(props.projectId).then(result => {
      if (!current) return
      if (result.status === 200 && Array.isArray(result.body?.items)) {
        mappings.value = result.body.items
        if (!mappingID.value && mappings.value.length === 1) mappingID.value = mappings.value[0].id
        mappingStatus.value = 'ready'
      } else mappingStatus.value = 'unavailable'
    }).catch(() => {
      if (current) mappingStatus.value = 'unavailable'
    })
  }
  error.value = ''
  discarding.value = false
  lastFocused = null
})

watch(delivery, () => {
  if (valueSource.value === 'file') valueSource.value = 'paste'
})

watch(valueSource, () => {
  resetFileRead()
  value.value = ''
  error.value = ''
}, { flush: 'sync' })

function resetFileRead() {
  fileRead++
  readingFile.value = false
  fileName.value = ''
}

async function readFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  resetFileRead()
  value.value = ''
  error.value = ''
  if (!file) return
  if (file.size < 8 || file.size > maxBytes.value) {
    input.value = ''
    error.value = limits.value
    return
  }
  const read = fileRead
  readingFile.value = true
  try {
    const body = await file.arrayBuffer()
    if (read !== fileRead) return
    const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(body)
    if (text.includes('\0')) throw new Error('Invalid text file')
    value.value = text
    fileName.value = file.name
  } catch {
    if (read !== fileRead) return
    input.value = ''
    error.value = t('variables.fileEncodingError')
  } finally {
    if (read === fileRead) readingFile.value = false
  }
}

function rawOffset(offset: number) {
  let index = 0
  for (let position = 0; position < offset; position++) {
    index += value.value.startsWith('\r\n', index) ? 2 : 1
  }
  return index
}

function paste(event: ClipboardEvent) {
  const pasted = event.clipboardData?.getData('text/plain')
  if (!pasted || !pasted.includes('\r')) return
  const input = event.target as HTMLTextAreaElement
  const start = input.selectionStart
  const end = input.selectionEnd
  event.preventDefault()
  value.value = value.value.slice(0, rawOffset(start)) + pasted + value.value.slice(rawOffset(end))
  input.setRangeText(normalized(pasted), start, end, 'end')
}

function editValue(event: Event) {
  const previous = displayValue.value
  const current = (event.target as HTMLTextAreaElement).value
  // The DOM uses LF. Keep the original line endings outside the edited range.
  let start = 0
  while (start < previous.length && start < current.length && previous[start] === current[start]) start++
  let suffix = 0
  while (suffix < previous.length - start && suffix < current.length - start &&
    previous[previous.length - suffix - 1] === current[current.length - suffix - 1]) suffix++
  value.value = value.value.slice(0, rawOffset(start)) + current.slice(start, current.length - suffix) +
    value.value.slice(rawOffset(previous.length - suffix))
}

async function requestClose() {
  if (pending.value) return
  if (viewOnly.value || !dirty.value) {
    emit('close')
    return
  }
  if (discarding.value) return
  lastFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null
  discarding.value = true
  await nextTick()
  keepEditing.value?.$el.focus()
}

async function continueEditing() {
  discarding.value = false
  await nextTick()
  lastFocused?.focus()
}

async function browse() {
  if (!mappingID.value || !externalEnvironment.value) return
  error.value = ''
  try {
    const result = await browseMapping(props.projectId, mappingID.value, externalEnvironment.value, externalPath.value)
    if (result.status === 200) catalogKeys.value = (result.body.secrets ?? []).map(item => item.key)
    else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

async function validateReference() {
  const mapping = mappings.value.find(item => item.id === mappingID.value)
  if (!mapping) return
  error.value = ''
  try {
    const result = await validateSecretBinding(session.csrf, props.projectId, {
      provider_id: mapping.provider_id,
      mapping_id: mapping.id,
      environment: externalEnvironment.value,
      path: externalPath.value,
      key: externalKey.value,
    })
    if (result.status !== 200) error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

async function save() {
  if (viewOnly.value || pending.value || readingFile.value || discarding.value || !dirty.value) return
  error.value = ''
  if (editingMetadata.value && (!/^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(name.value) || name.value.startsWith('AFLOW_'))) {
    error.value = t('variables.nameRule')
    return
  }
  if (editingMetadata.value && bytes(description.value) > 1024) {
    error.value = t('variables.descriptionLimit')
    return
  }
  if (editingValue.value && (value.value.includes('\0') || bytes(value.value) > maxBytes.value ||
    bytes(value.value) < (props.secret ? 8 : 1))) {
    error.value = limits.value
    return
  }
  if (props.mode === 'create' && secretOrigin.value === 'external' && (!mappingID.value || !externalEnvironment.value.trim() || !externalKey.value.trim())) {
    error.value = t('variables.externalRequired')
    return
  }
  const projectId = props.projectId
  pending.value = true
  try {
    const data = { name: name.value, description: description.value }
    let result
    if (props.mode === 'create') {
      result = await createVariable(session.csrf, projectId, {
        ...data,
        value: secretOrigin.value === 'external' ? '' : value.value,
        kind: props.secret ? 'secret' : 'variable',
        delivery: delivery.value,
        ...(props.secret ? { policy: policy.value } : {}),
        ...(props.secret && secretOrigin.value === 'external' ? {
          source: 'external' as const,
          provider_id: mappings.value.find(item => item.id === mappingID.value)?.provider_id,
          mapping_id: mappingID.value,
          external_environment: externalEnvironment.value,
          external_path: externalPath.value,
          external_key: externalKey.value,
        } : {}),
      })
    } else if (props.item && props.mode === 'edit') {
      const changes: Partial<VariableMetadata> = {}
      if (data.name !== props.item.name) changes.name = data.name
      if (data.description !== props.item.description) changes.description = data.description
      if (policyChanged.value) changes.policy = policy.value
      result = await updateVariable(session.csrf, projectId, props.item.id, changes)
    } else if (props.item) {
      result = await replaceVariableValue(session.csrf, projectId, props.item.id, value.value)
    }
    if (projectId !== props.projectId || !props.open) return
    if (result && (result.status === 200 || result.status === 201)) {
      if (props.secret) {
        value.value = ''
        resetFileRead()
        if (fileInput.value) fileInput.value.value = ''
      }
      emit('saved', result.body)
      return
    }
    error.value = errorText(apiCode(result?.body) || 'unknown')
  } catch (failure) {
    error.value = errorText(failure instanceof APIClientError ? failure.code : 'unknown')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AppDrawer
    :open="open"
    :title="t(`variables.${mode}${secret ? 'Secret' : 'Variable'}`)"
    :description="viewOnly ? item?.name : t(secret ? 'variables.secretSummary' : 'variables.summary')"
    :return-focus="returnFocus"
    :close-disabled="pending"
    content-class="variable-drawer"
    @update:open="requestClose"
  >
    <form
      class="variable-editor"
      :aria-busy="pending"
      @submit.prevent="save"
    >
      <div class="variable-editor-body">
        <pre
          v-if="viewOnly"
          class="variable-full-value"
        >{{ item?.value }}</pre>
        <template v-else>
          <fieldset :disabled="pending || discarding">
            <template v-if="editingMetadata">
              <FormField
                :label="t('variables.name')"
                name="variable-editor-name"
              >
                <input
                  id="variable-editor-name"
                  v-model="name"
                  required
                  pattern="[A-Za-z_][A-Za-z0-9_]{0,63}"
                  autocomplete="off"
                  spellcheck="false"
                >
              </FormField>
              <FormField
                :label="t('variables.description')"
                name="variable-editor-description"
              >
                <input
                  id="variable-editor-description"
                  v-model="description"
                >
              </FormField>
            </template>
            <template v-if="secret && editingMetadata">
              <FormField
                v-if="mode === 'create'"
                :label="t('variables.source')"
                name="variable-editor-origin"
              >
                <select
                  id="variable-editor-origin"
                  v-model="secretOrigin"
                >
                  <option value="builtin">
                    {{ t('variables.sourceBuiltin') }}
                  </option>
                  <option value="external">
                    {{ t('variables.sourceExternal') }}
                  </option>
                </select>
              </FormField>
              <p
                v-else-if="item?.source === 'external'"
                class="summary"
              >
                {{ t('variables.sourceExternal') }} · {{ item.external_environment }} {{ item.external_path }} {{ item.external_key }}
              </p>
              <template v-if="mode === 'create' && secretOrigin === 'external'">
                <p
                  v-if="mappingStatus === 'unavailable'"
                  class="summary"
                >
                  {{ t('variables.mappingUnavailable') }}
                </p>
                <FormField
                  :label="t('variables.mapping')"
                  name="variable-editor-mapping"
                >
                  <select
                    id="variable-editor-mapping"
                    v-model="mappingID"
                    required
                  >
                    <option value="">
                      —
                    </option>
                    <option
                      v-for="mapping in mappings"
                      :key="mapping.id"
                      :value="mapping.id"
                    >
                      {{ mapping.provider_name || mapping.provider_id }} · {{ mapping.external_project_id }}
                    </option>
                  </select>
                </FormField>
                <FormField
                  :label="t('variables.externalEnvironment')"
                  name="variable-editor-external-env"
                >
                  <input
                    id="variable-editor-external-env"
                    v-model="externalEnvironment"
                    required
                  >
                </FormField>
                <FormField
                  :label="t('variables.externalPath')"
                  name="variable-editor-external-path"
                >
                  <input
                    id="variable-editor-external-path"
                    v-model="externalPath"
                    required
                  >
                </FormField>
                <FormField
                  :label="t('variables.externalKey')"
                  name="variable-editor-external-key"
                >
                  <input
                    id="variable-editor-external-key"
                    v-model="externalKey"
                    required
                    list="variable-editor-keys"
                  >
                  <datalist id="variable-editor-keys">
                    <option
                      v-for="key in catalogKeys"
                      :key="key"
                      :value="key"
                    />
                  </datalist>
                </FormField>
                <AppButton
                  type="button"
                  variant="secondary"
                  :disabled="pending || !mappingID || !externalEnvironment"
                  @click="browse"
                >
                  {{ t('variables.browse') }}
                </AppButton>
                <AppButton
                  type="button"
                  variant="secondary"
                  :disabled="pending || !mappingID || !externalKey"
                  @click="validateReference"
                >
                  {{ t('variables.validateReference') }}
                </AppButton>
              </template>
              <FormField
                v-if="mode === 'create'"
                :label="t('variables.type')"
                name="variable-editor-delivery"
              >
                <select
                  id="variable-editor-delivery"
                  v-model="delivery"
                >
                  <option value="env">
                    {{ t('variables.deliveryEnv') }}
                  </option>
                  <option value="file">
                    {{ t('variables.deliveryFile') }}
                  </option>
                </select>
              </FormField>
              <p
                v-if="mode === 'create' && secret"
                class="caption"
              >
                {{ t('ops.fileSecretHint') }}
              </p>
              <label class="variable-policy-option">
                <input
                  v-model="refsOnly"
                  type="checkbox"
                >
                {{ t('variables.protectedRefs') }}
              </label>
              <label class="variable-policy-option">
                <input
                  v-model="runnersOnly"
                  type="checkbox"
                >
                {{ t('variables.protectedRunners') }}
              </label>
              <p
                v-if="!refsOnly || !runnersOnly"
                class="summary variable-value-hint"
              >
                {{ t('variables.labWarning') }}
              </p>
              <FormField
                :label="t('variables.launchSources')"
                name="variable-editor-sources"
              >
                <select
                  id="variable-editor-sources"
                  v-model="selectedSources"
                  multiple
                  size="3"
                  aria-describedby="variable-editor-sources-hint"
                >
                  <option
                    v-for="source in launchSources"
                    :key="source"
                    :value="source"
                  >
                    {{ t(`variables.sources.${source}`) }}
                  </option>
                </select>
              </FormField>
              <p
                id="variable-editor-sources-hint"
                class="summary variable-value-hint"
              >
                {{ t('variables.sourcesHint') }}
              </p>
              <FormField
                v-if="environmentStatus === 'ready' && (environments.length || selectedEnvironments.length)"
                :label="t('variables.environment')"
                name="variable-editor-environments"
              >
                <select
                  id="variable-editor-environments"
                  v-model="selectedEnvironments"
                  multiple
                  :aria-describedby="'variable-editor-environment-hint'"
                >
                  <option
                    v-for="environment in environments"
                    :key="environment.id"
                    :value="environment.id"
                  >
                    {{ environment.name }}
                  </option>
                  <option
                    v-for="id in selectedEnvironments.filter(id => !environments.some(environment => environment.id === id))"
                    :key="id"
                    :value="id"
                  >
                    {{ id }}
                  </option>
                </select>
              </FormField>
              <p
                v-if="environmentStatus !== 'ready' || environments.length || selectedEnvironments.length"
                id="variable-editor-environment-hint"
                class="summary variable-value-hint"
              >
                {{ environmentStatus === 'ready' ? t('variables.environmentHint') : t(environmentStatus === 'loading' ? 'variables.environmentLoading' : 'variables.environmentUnavailable') }}
              </p>
            </template>
            <template v-if="editingValue">
              <FormField
                v-if="fileSecret"
                :label="t('variables.fileSource')"
                name="variable-editor-file-source"
              >
                <select
                  id="variable-editor-file-source"
                  v-model="valueSource"
                  aria-describedby="variable-editor-file-hint"
                >
                  <option value="paste">
                    {{ t('variables.filePaste') }}
                  </option>
                  <option value="file">
                    {{ t('variables.fileUpload') }}
                  </option>
                </select>
              </FormField>
              <p
                v-if="fileSecret"
                id="variable-editor-file-hint"
                class="summary variable-value-hint"
              >
                {{ t('variables.filePathHint') }}
              </p>
              <div
                v-if="fileSecret && valueSource === 'file'"
                class="field"
              >
                <span id="variable-editor-file-label">{{ t('variables.fileInput') }}</span>
                <div class="variable-file-picker">
                  <input
                    id="variable-editor-file"
                    ref="fileInput"
                    type="file"
                    hidden
                    @change="readFile"
                  >
                  <AppButton
                    type="button"
                    variant="secondary"
                    size="sm"
                    aria-describedby="variable-editor-file-label variable-editor-value-hint"
                    @click="fileInput?.click()"
                  >
                    {{ t('variables.fileChoose') }}
                  </AppButton>
                  <span
                    role="status"
                    :title="fileName"
                  >{{ fileName || t('variables.fileUnselected') }}</span>
                </div>
              </div>
              <FormField
                v-else
                :label="t('variables.value')"
                name="variable-editor-value"
              >
                <textarea
                  id="variable-editor-value"
                  :value="displayValue"
                  aria-describedby="variable-editor-value-hint"
                  required
                  rows="7"
                  autocomplete="off"
                  spellcheck="false"
                  @input="editValue"
                  @paste="paste"
                />
              </FormField>
              <p
                id="variable-editor-value-hint"
                class="summary variable-value-hint"
              >
                {{ limits }} · {{ t('variables.valueCount', { lines, characters }) }}
              </p>
            </template>
            <dl class="variable-metadata">
              <dt>{{ t('variables.type') }}</dt>
              <dd>{{ t(!secret ? 'variables.typeVariable' : delivery === 'file' ? 'variables.deliveryFile' : 'variables.deliveryEnv') }}</dd>
              <dt>{{ t('variables.environment') }}</dt>
              <dd>{{ selectedEnvironments.length ? t('variables.environmentCount', { count: selectedEnvironments.length }) : t('variables.allEnvironments') }}</dd>
              <dt>{{ t('variables.access') }}</dt>
              <dd>{{ t(!secret ? 'variables.allJobs' : refsOnly && runnersOnly ? 'variables.protectedAccess' : refsOnly ? 'variables.protectedRefs' : runnersOnly ? 'variables.protectedRunners' : 'variables.verifiedRuns') }}</dd>
              <template v-if="secret && name">
                <dt>{{ t('variables.usage') }}</dt>
                <dd><code>{{ '$' + name }}</code></dd>
              </template>
              <template v-if="item">
                <dt>{{ t('variables.updated') }}</dt>
                <dd>{{ new Date(item.updated_at).toLocaleString(locale) }}</dd>
                <template v-if="secret">
                  <dt>{{ t('variables.value') }}</dt>
                  <dd>{{ item.source === 'external' ? t('variables.externalHeld') : t(item.has_value ? 'variables.hidden' : 'variables.noValue') }}</dd>
                </template>
              </template>
            </dl>
          </fieldset>
          <p
            v-if="error"
            class="alert"
            role="alert"
          >
            {{ error }}
          </p>
        </template>
      </div>
      <footer class="variable-editor-footer">
        <template v-if="discarding">
          <p role="alert">
            {{ t('variables.discardQuestion') }}
          </p>
          <AppButton
            ref="keepEditing"
            variant="secondary"
            @click="continueEditing"
          >
            {{ t('variables.keepEditing') }}
          </AppButton>
          <AppButton
            variant="danger"
            @click="emit('close')"
          >
            {{ t('variables.discard') }}
          </AppButton>
        </template>
        <template v-else>
          <AppButton
            variant="secondary"
            :disabled="pending"
            @click="requestClose"
          >
            {{ t(viewOnly ? 'shell.close' : 'identity.cancel') }}
          </AppButton>
          <AppButton
            v-if="!viewOnly"
            type="submit"
            :disabled="!dirty || readingFile || (valueSource === 'file' && !fileName)"
            :pending="pending"
          >
            {{ t('variables.save') }}
          </AppButton>
        </template>
      </footer>
    </form>
  </AppDrawer>
</template>

<style scoped>
:global(.modal-content[data-variant="drawer"].variable-drawer) {
  inset: 0 0 0 auto;
  width: min(560px, 100%);
  border-radius: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 20px 20px 0;
  animation: variable-drawer-in 160ms ease-out;
}

:global(.modal-content[data-variant="drawer"].variable-drawer[data-state="closed"]) {
  animation: variable-drawer-out 160ms ease-in;
}

@keyframes variable-drawer-in {
  from { transform: translateX(100%); }
}

@keyframes variable-drawer-out {
  to { transform: translateX(100%); }
}

@media (prefers-reduced-motion: reduce) {
  :global(.modal-content[data-variant="drawer"].variable-drawer),
  :global(.modal-content[data-variant="drawer"].variable-drawer[data-state="closed"]) {
    animation: none;
  }
}

.variable-editor {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.variable-editor-body {
  flex: 1;
  overflow: auto;
  padding: 12px 3px;
  margin-inline: -3px;
}

.variable-editor fieldset {
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  padding: 0;
  border: 0;
}

.variable-policy-option {
  display: flex;
  align-items: center;
  gap: 8px;
}

.variable-editor textarea { resize: vertical; }
.variable-file-picker { display: flex; align-items: center; gap: .5rem; min-width: 0; }
.variable-file-picker button { flex-shrink: 0; }
.variable-file-picker > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.variable-value-hint { margin: -4px 0 0; }

.variable-metadata {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.65fr);
  gap: 8px 12px;
  margin: 0;
  font-size: 13px;
}

.variable-metadata dt { color: var(--af-muted); }
.variable-metadata dd { margin: 0; overflow-wrap: anywhere; }

.variable-full-value {
  margin: 0;
  padding: 12px;
  background: var(--af-subtle);
  border-radius: 8px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.variable-editor-footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
  border-top: 1px solid var(--af-border);
  padding-block: 12px;
}

.variable-editor-footer p { width: 100%; margin: 0; }
</style>
