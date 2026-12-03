<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiCode } from '../api/identity'
import { previewLaunch, type LaunchInput, type LaunchPreview, type PipelineDefinition } from '../api/definitions'
import { createRun } from '../api/engine'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import AppButton from './AppButton.vue'
import AppModal from './AppModal.vue'

const props = defineProps<{
  open: boolean
  projectId: string
  definitions: PipelineDefinition[]
}>()
const emit = defineEmits<{ 'update:open': [boolean]; started: [id: string] }>()
const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()

const definitionID = ref('')
const kind = ref<'branch' | 'tag'>('branch')
const name = ref('main')
const values = ref<Record<string, unknown>>({})
const preview = ref<LaunchPreview | null>(null)
const previewKey = ref('')
const pending = ref('')
const error = ref('')

const usable = computed(() => props.definitions.filter(item => item.enabled && !item.missing))
const selected = computed(() => usable.value.find(item => item.id === definitionID.value))
const gitDocument = computed(() => selected.value?.source === 'git')
const refName = computed(() => {
  const leaf = name.value.trim()
  if (!leaf) return ''
  return `${kind.value === 'tag' ? 'refs/tags/' : 'refs/heads/'}${leaf}`
})
const currentKey = computed(() => `${definitionID.value}\n${selected.value?.source === 'git' ? refName.value : refName.value}`)
const resolved = computed(() => preview.value && previewKey.value === currentKey.value ? preview.value : null)
const tags = computed(() => [...new Set((resolved.value?.jobs ?? []).flatMap(job => job.tags))])

watch(() => props.open, (open) => {
  if (!open) return
  error.value = ''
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

function setValue(input: LaunchInput, value: unknown) {
  values.value = { ...values.value, [input.name]: value }
}

function toggleMany(input: LaunchInput, option: string, checked: boolean) {
  const current = Array.isArray(values.value[input.name]) ? values.value[input.name] as string[] : []
  const next = checked ? [...current, option] : current.filter(item => item !== option)
  setValue(input, next)
}

async function resolve() {
  if (!selected.value || pending.value) return
  if (gitDocument.value && !refName.value) {
    error.value = t('engine.launch.refRequired')
    return
  }
  pending.value = 'resolve'
  error.value = ''
  const key = currentKey.value
  const ref = gitDocument.value ? refName.value : ''
  try {
    const result = await previewLaunch(session.csrf, props.projectId, selected.value.id, ref)
    if (key !== currentKey.value) return
    if (result.status !== 200 || !result.body) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    preview.value = result.body
    previewKey.value = key
    const next: Record<string, unknown> = {}
    for (const input of result.body.inputs) next[input.name] = input.type === 'multi_choice' && Array.isArray(input.value) ? [...input.value] : input.value
    values.value = next
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function submit() {
  if (!selected.value || !resolved.value || pending.value) return
  pending.value = 'run'
  error.value = ''
  const inputs: Record<string, unknown> = {}
  for (const input of resolved.value.inputs) {
    if (Object.prototype.hasOwnProperty.call(values.value, input.name)) inputs[input.name] = values.value[input.name]
  }
  try {
    const result = await createRun(session.csrf, props.projectId, {
      definition_id: selected.value.id,
      ...(gitDocument.value && refName.value ? { ref: refName.value } : {}),
      ...(Object.keys(inputs).length ? { inputs } : {}),
    })
    if ((result.status === 201 || result.status === 200) && result.body?.id) {
      emit('update:open', false)
      emit('started', result.body.id)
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
  <AppModal
    :open="open"
    :title="t('engine.launch.title')"
    :description="t('engine.launch.summary')"
    variant="panel"
    @update:open="emit('update:open', $event)"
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
            autocomplete="off"
            spellcheck="false"
          >
        </label>
      </div>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <div class="row-actions">
        <AppButton
          type="button"
          variant="secondary"
          :pending="pending === 'resolve'"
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
        <fieldset v-if="resolved.inputs.length">
          <legend>{{ t('engine.launch.inputs') }}</legend>
          <label
            v-for="input in resolved.inputs"
            :key="input.name"
          >
            {{ input.label || input.name }}
            <input
              v-if="input.type === 'boolean'"
              type="checkbox"
              :checked="values[input.name] === true"
              @change="setValue(input, ($event.target as HTMLInputElement).checked)"
            >
            <input
              v-else-if="input.type === 'integer' || input.type === 'number'"
              class="app-control"
              type="number"
              :step="input.type === 'integer' ? 1 : 'any'"
              :value="Number(values[input.name] ?? 0)"
              @input="setValue(input, input.type === 'integer' ? Number.parseInt(($event.target as HTMLInputElement).value, 10) : Number(($event.target as HTMLInputElement).value))"
            >
            <select
              v-else-if="input.type === 'choice'"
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
            <span
              v-else-if="input.type === 'multi_choice'"
              class="launch-choices"
            >
              <label
                v-for="option in input.options"
                :key="option"
              >
                <input
                  type="checkbox"
                  :checked="Array.isArray(values[input.name]) && (values[input.name] as string[]).includes(option)"
                  @change="toggleMany(input, option, ($event.target as HTMLInputElement).checked)"
                >
                {{ option }}
              </label>
            </span>
            <input
              v-else
              class="app-control"
              :value="String(values[input.name] ?? '')"
              @input="setValue(input, ($event.target as HTMLInputElement).value)"
            >
          </label>
        </fieldset>
        <div class="row-actions">
          <AppButton
            type="submit"
            :disabled="!resolved"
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
.launch-form, .launch-facts, .launch-choices { display: grid; gap: 0.75rem; }
.launch-ref { display: grid; grid-template-columns: minmax(8rem, 12rem) 1fr; gap: 0.75rem; }
.launch-source { max-height: 14rem; overflow: auto; white-space: pre-wrap; }
label { display: grid; gap: 0.25rem; }
label:has(> input[type="checkbox"]) { display: flex; align-items: center; gap: 0.5rem; }
</style>
