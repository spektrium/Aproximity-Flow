<script setup lang="ts">
import { computed, defineAsyncComponent, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { previewLaunch, type LaunchInput, type LaunchPreview, type PipelineDefinition } from '../api/definitions'
import { createRun } from '../api/engine'
import { useApiFailure } from '../composables/apiFailure'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import AppButton from './AppButton.vue'
import AppModal from './AppModal.vue'
import type { Diagnostic } from '../api/errors'
const AppMultiSelect = defineAsyncComponent(() => import('./AppMultiSelect.vue'))

const props = defineProps<{
  open: boolean
  projectId: string
  definitions: PipelineDefinition[]
}>()
const emit = defineEmits<{ 'update:open': [boolean]; started: [id: string] }>()
const { t } = useI18n()
const { describe } = useApiFailure()
const session = useSessionStore()
const toasts = useToasts()

const definitionID = ref('')
const kind = ref<'branch' | 'tag'>('branch')
const name = ref('main')
const values = ref<Record<string, unknown>>({})
const preview = ref<LaunchPreview | null>(null)
const previewKey = ref('')
const pending = ref('')
const error = ref('')
const diagnostics = ref<Diagnostic[]>([])
const diagnosticCopy = ref('')

const usable = computed(() => props.definitions.filter(item => item.enabled && !item.missing))
const selected = computed(() => usable.value.find(item => item.id === definitionID.value))
const gitDocument = computed(() => selected.value?.source === 'git')
const refName = computed(() => {
  const leaf = name.value.trim()
  if (!leaf) return ''
  return `${kind.value === 'tag' ? 'refs/tags/' : 'refs/heads/'}${leaf}`
})
const currentKey = computed(() => `${props.projectId}\n${definitionID.value}\n${gitDocument.value ? refName.value : ''}`)
const resolved = computed(() => preview.value && previewKey.value === currentKey.value ? preview.value : null)
const tags = computed(() => [...new Set((resolved.value?.jobs ?? []).flatMap(job => job.tags))])

let request = 0
watch([() => props.open, () => props.projectId], ([open]) => {
  request++
  pending.value = ''
  if (!open) return
  error.value = ''
  diagnostics.value = []
  diagnosticCopy.value = ''
  preview.value = null
  previewKey.value = ''
  definitionID.value = usable.value[0]?.id ?? ''
  values.value = {}
})
watch(usable, (items) => {
  if (!items.some(item => item.id === definitionID.value)) definitionID.value = items[0]?.id ?? ''
})
watch([definitionID, kind, name], () => {
  preview.value = null
  previewKey.value = ''
})

function close(open: boolean) {
  if (pending.value !== 'run') emit('update:open', open)
}

function setValue(input: LaunchInput, value: unknown) {
  values.value = { ...values.value, [input.name]: value }
}

const launchInputPrefix = useId()
function selectedOptions(input: LaunchInput) {
  const value = values.value[input.name]
  return Array.isArray(value) ? value as string[] : []
}

async function resolve() {
  if (!selected.value || pending.value) return
  if (gitDocument.value && !refName.value) {
    error.value = t('engine.launch.refRequired')
    return
  }
  pending.value = 'resolve'
  error.value = ''
  diagnostics.value = []
  diagnosticCopy.value = ''
  const key = currentKey.value
  const active = ++request
  const ref = gitDocument.value ? refName.value : ''
  try {
    const result = await previewLaunch(session.csrf, props.projectId, selected.value.id, ref)
    if (active !== request || key !== currentKey.value) return
    if (result.status !== 200 || !result.body) {
      const described = describe(result.status, result.body, result.requestID)
      error.value = described.text
      diagnostics.value = described.failure.diagnostics
      diagnosticCopy.value = described.copy
      return
    }
    preview.value = result.body
    previewKey.value = key
    const next: Record<string, unknown> = {}
    for (const input of result.body.inputs) next[input.name] = input.type === 'multi_choice' && Array.isArray(input.value) ? [...input.value] : input.value
    values.value = next
  } catch {
    if (active === request) {
      error.value = describe(0, null).text
      diagnostics.value = []
    }
  } finally {
    if (active === request) pending.value = ''
  }
}

async function copyDiagnostics() {
  if (!diagnosticCopy.value) return
  await navigator.clipboard.writeText(diagnosticCopy.value)
  toasts.push('success', t('ops.copied'))
}

async function submit() {
  if (!selected.value || !resolved.value || pending.value) return
  pending.value = 'run'
  const active = ++request
  error.value = ''
  diagnostics.value = []
  diagnosticCopy.value = ''
  const inputs: Record<string, unknown> = {}
  for (const input of resolved.value.inputs) {
    if (Object.prototype.hasOwnProperty.call(values.value, input.name)) inputs[input.name] = values.value[input.name]
  }
  try {
    const result = await createRun(session.csrf, props.projectId, {
      definition_id: selected.value.id,
      ...(gitDocument.value && refName.value ? { ref: refName.value, expected_sha: resolved.value.sha } : {}),
      ...(Object.keys(inputs).length ? { inputs } : {}),
    })
    if (active !== request) return
    if ((result.status === 201 || result.status === 200) && result.body?.id) {
      emit('update:open', false)
      emit('started', result.body.id)
      return
    }
    const described = describe(result.status, result.body, result.requestID)
    if (described.failure.code === 'conflict' || described.failure.code === 'launch_changed') preview.value = null
    error.value = described.failure.code === 'launch_changed' ? t('engine.launch.changed') : described.text
    diagnostics.value = described.failure.diagnostics
    diagnosticCopy.value = described.copy
  } catch {
    if (active === request) error.value = describe(0, null).text
  } finally {
    if (active === request) pending.value = ''
  }
}
</script>

<template>
  <AppModal
    :open="open"
    :title="t('engine.launch.title')"
    :description="t('engine.launch.summary')"
    variant="panel"
    :close-disabled="pending === 'run'"
    @update:open="close"
  >
    <p
      v-if="!usable.length"
      class="dashboard-empty"
    >
      {{ t('engine.launch.noDefinitions') }}
    </p>
    <form
      v-else
      class="launch-form"
      @submit.prevent="submit"
    >
      <label>
        {{ t('engine.launch.definition') }}
        <select
          v-model="definitionID"
          class="app-control"
          :disabled="pending !== ''"
        >
          <option
            v-for="item in usable"
            :key="item.id"
            :value="item.id"
          >
            {{ item.name }} · {{ item.path }} · {{ item.source }}
          </option>
        </select>
      </label>
      <div
        v-if="gitDocument"
        class="launch-ref"
      >
        <label>
          {{ t('engine.launch.refKind') }}
          <select
            v-model="kind"
            class="app-control"
            :disabled="pending !== ''"
          >
            <option value="branch">
              {{ t('engine.launch.branch') }}
            </option>
            <option value="tag">
              {{ t('engine.launch.tag') }}
            </option>
          </select>
        </label>
        <label>
          {{ t('engine.launch.refName') }}
          <input
            v-model="name"
            class="app-control"
            :disabled="pending !== ''"
            autocomplete="off"
            spellcheck="false"
          >
        </label>
      </div>
      <div
        v-if="error"
        class="alert launch-alert"
        role="alert"
      >
        <p>{{ error }}</p>
        <ul
          v-if="diagnostics.length"
          class="launch-diagnostics"
        >
          <li
            v-for="(item, index) in diagnostics"
            :key="index"
          >
            <strong v-if="item.file || item.field">{{ [item.file, item.field].filter(Boolean).join(' · ') }}</strong>
            <span v-if="item.line"> · {{ item.line }}{{ item.column ? ':' + item.column : '' }}</span>
            <div>{{ item.message }}</div>
            <div v-if="item.suggestion">
              {{ item.suggestion }}
            </div>
          </li>
        </ul>
        <AppButton
          v-if="diagnosticCopy"
          type="button"
          variant="secondary"
          @click="copyDiagnostics"
        >
          {{ t('ops.copyDiagnostics') }}
        </AppButton>
      </div>
      <div class="row-actions">
        <AppButton
          variant="secondary"
          :disabled="pending === 'run'"
          @click="close(false)"
        >
          {{ t('shell.close') }}
        </AppButton>
        <AppButton
          type="button"
          variant="secondary"
          :pending="pending === 'resolve'"
          :disabled="pending === 'run'"
          @click="resolve"
        >
          {{ t('engine.launch.resolve') }}
        </AppButton>
      </div>
      <template v-if="resolved">
        <dl class="launch-facts">
          <div>
            <dt>{{ t('engine.launch.commit') }}</dt><dd class="mono">
              {{ resolved.sha || '—' }}
            </dd>
          </div>
          <div>
            <dt>{{ t('engine.launch.trust') }}</dt><dd>{{ resolved.trust_reason }}</dd>
          </div>
          <div>
            <dt>{{ t(resolved.protected ? 'engine.protectedRun' : 'engine.unprotectedRun') }}</dt>
            <dd>{{ resolved.protected_resources.length ? resolved.protected_resources.map(item => item.name).join(', ') : '—' }}</dd>
          </div>
          <div>
            <dt>{{ t('engine.launch.runners') }}</dt><dd>{{ tags.length ? tags.join(', ') : '—' }}</dd>
          </div>
        </dl>
        <fieldset
          v-if="resolved.inputs.length"
          :disabled="pending !== ''"
        >
          <legend>{{ t('engine.launch.inputs') }}</legend>
          <div
            v-for="input in resolved.inputs"
            :key="input.name"
            class="launch-input"
            :class="{ boolean: input.type === 'boolean' }"
          >
            <input
              v-if="input.type === 'boolean'"
              :id="launchInputPrefix + input.name"
              type="checkbox"
              :checked="values[input.name] === true"
              @change="setValue(input, ($event.target as HTMLInputElement).checked)"
            >
            <div class="launch-input-copy">
              <label :for="launchInputPrefix + input.name">{{ input.label || input.name }}</label>
              <p
                v-if="input.description"
                class="caption"
              >
                {{ input.description }}
              </p>
              <details>
                <summary>{{ t('ops.technicalName') }}</summary>
                <code>{{ input.name }}</code>
              </details>
              <input
                v-if="input.type === 'integer' || input.type === 'number'"
                :id="launchInputPrefix + input.name"
                class="app-control"
                type="number"
                :step="input.type === 'integer' ? 1 : 'any'"
                :value="Number(values[input.name] ?? 0)"
                :required="input.required"
                @input="setValue(input, ($event.target as HTMLInputElement).value === '' ? undefined : ($event.target as HTMLInputElement).valueAsNumber)"
              >
              <select
                v-else-if="input.type === 'choice'"
                :id="launchInputPrefix + input.name"
                class="app-control"
                :value="String(values[input.name] ?? '')"
                @change="setValue(input, ($event.target as HTMLSelectElement).value)"
              >
                <option
                  v-for="option in input.options"
                  :key="option"
                  :value="option"
                >
                  {{ option }}
                </option>
              </select>
              <AppMultiSelect
                v-else-if="input.type === 'multi_choice'"
                :id="launchInputPrefix + input.name"
                :label="input.label || input.name"
                :model-value="selectedOptions(input)"
                :options="input.options ?? []"
                :disabled="pending !== ''"
                @update:model-value="setValue(input, $event)"
              />
              <input
                v-else-if="input.type !== 'boolean'"
                :id="launchInputPrefix + input.name"
                class="app-control"
                :value="String(values[input.name] ?? '')"
                @input="setValue(input, ($event.target as HTMLInputElement).value)"
              >
            </div>
          </div>
        </fieldset>
        <div class="row-actions">
          <AppButton
            type="submit"
            :disabled="!resolved || pending === 'resolve'"
            :pending="pending === 'run'"
          >
            {{ t('engine.run') }}
          </AppButton>
        </div>
        <pre
          v-if="resolved.source_preview"
          class="launch-source"
        >{{ resolved.source_preview }}</pre>
      </template>
    </form>
  </AppModal>
</template>

<style scoped>
.launch-form, .launch-facts { display: grid; gap: 12px; min-width: 0; }
.launch-ref { display: grid; grid-template-columns: minmax(0, 10rem) minmax(0, 1fr); gap: 12px; }
.launch-facts { grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 0; padding: 12px; border: 1px solid var(--af-border); border-radius: 6px; background: var(--af-subtle); }
.launch-facts dd { margin: 2px 0 0; overflow-wrap: anywhere; }
.launch-facts dt { color: var(--af-muted); }
.launch-source { max-height: 14rem; margin: 0; padding: 12px; border-radius: 6px; background: var(--af-subtle); overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
fieldset { display: grid; min-width: 0; gap: 8px; margin: 0; padding: 12px; border: 1px solid var(--af-border); border-radius: 6px; }
@media (max-width: 460px) {
  .launch-ref, .launch-facts { grid-template-columns: minmax(0, 1fr); }
}
label { display: grid; gap: 0.25rem; }
.launch-alert { display: grid; justify-items: start; align-items: start; color: var(--af-text); }
.launch-alert .launch-diagnostics, .launch-alert .launch-diagnostics div { color: var(--af-text); }
.launch-input { display: grid; min-width: 0; gap: 4px; }
.launch-input.boolean { grid-template-columns: auto 1fr; align-items: start; gap: 8px; }
.launch-input-copy { display: grid; min-width: 0; gap: 4px; }
.launch-diagnostics { margin: 8px 0; padding-left: 1.2rem; }
.launch-diagnostics li { margin: 6px 0; }
</style>
