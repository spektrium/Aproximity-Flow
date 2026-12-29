<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiCode } from '../api/identity'
import { listIntegrations, previewSwitch, searchRepos, switchSource, type GitBinding, type GitIntegration, type GitRepo, type GitSwitchPreview } from '../api/git'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import AppButton from './AppButton.vue'
import AppModal from './AppModal.vue'
import AppSelect from './AppSelect.vue'

const props = defineProps<{ binding: GitBinding; source: GitIntegration }>()
const emit = defineEmits<{ close: []; done: [cleanup: boolean, id: string] }>()
const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const targets = ref<GitIntegration[]>([])
const selected = ref(props.binding.return_integration_id || '')
const fixed = !!props.binding.return_external_id
const external = ref(props.binding.return_external_id || '')
const query = ref('')
const repos = ref<GitRepo[]>([])
const searched = ref(false)
const pending = ref('')
const failure = ref('')
const approved = ref(false)
const preview = ref<GitSwitchPreview>()
const label = computed(() => t(props.source.provider === 'github' ? 'git.returnSource' : 'git.changeSource'))
let disposed = false
onUnmounted(() => { disposed = true })

function reset() {
  approved.value = false
  preview.value = undefined
  failure.value = ''
}

function changed(id: string) {
  reset()
  selected.value = id
  external.value = ''
  repos.value = []
  query.value = ''
  searched.value = false
}

function message(body: unknown) {
  const code = apiCode(body)
  if (code === 'project_busy') return t('git.busySource')
  if (code === 'source_mismatch') return t('git.refMismatch')
  if (code === 'conflict') return t('git.sourceConflict')
  return errorText(code || 'unknown')
}

async function run(step: 'load' | 'find' | 'check' | 'apply') {
  if (pending.value || !props.binding.project_id) return
  pending.value = step
  failure.value = ''
  const project = props.binding.project_id
  const target = { binding_id: props.binding.id, integration_id: selected.value, external_id: external.value }
  try {
    if (step === 'load') {
      const response = await listIntegrations(props.source.organization_id)
      if (response.status !== 200) { failure.value = message(response.body); return }
      targets.value = response.body.items.filter(item => item.status === 'active' && (fixed ? item.id === selected.value : item.provider === 'github'))
      if (!targets.value.length) failure.value = t('git.noTarget')
      else if (targets.value.length === 1) selected.value = targets.value[0].id
    } else if (step === 'find') {
      reset()
      external.value = ''
      searched.value = false
      repos.value = []
      const response = await searchRepos(selected.value, { q: query.value.trim(), archived: 'false' })
      if (response.status !== 200) { failure.value = message(response.body); return }
      repos.value = response.body.items.filter(item => !item.imported)
      searched.value = true
    } else if (step === 'check') {
      reset()
      const response = await previewSwitch(session.csrf, project, target)
      if (response.status !== 200 || !response.body?.confirmation) failure.value = message(response.body)
      else preview.value = response.body
    } else if (approved.value && preview.value) {
      const response = await switchSource(session.csrf, project, target, preview.value.confirmation)
      if (disposed) return
      reset()
      if (response.status === 200 && response.body?.switched) emit('done', response.body.cleanup_required, selected.value)
      else failure.value = message(response.body)
    }
  } catch {
    reset()
    failure.value = step === 'apply' ? t('git.switchUnknown') : errorText('network')
  } finally {
    pending.value = ''
  }
}
onMounted(() => run('load'))
</script>

<template>
  <AppModal
    open
    :title="label"
    :description="t('git.switchSummary')"
    :close-disabled="pending === 'apply'"
    @update:open="!$event && emit('close')"
  >
    <div
      class="switch-form"
      :aria-busy="!!pending"
    >
      <strong>{{ binding.full_name || binding.name }} · {{ source.name }}</strong>
      <p
        v-if="failure"
        class="alert"
        role="alert"
      >
        {{ failure }}
      </p>
      <p
        v-if="pending === 'load'"
        role="status"
      >
        {{ t('git.loading') }}
      </p>
      <template v-if="targets.length && !preview">
        <label
          class="field"
          for="switch-target"
        >
          <span>{{ t('git.connection') }}</span>
          <AppSelect
            id="switch-target"
            :model-value="selected"
            :label="t('git.connection')"
            :disabled="fixed || !!pending"
            :options="[{value: '', label: t('ux.choose')}, ...targets.map(i => ({ value: i.id, label: i.name + ' · ' + i.provider }))]"
            @update:model-value="changed"
          />
        </label>
        <form
          v-if="!fixed && selected"
          @submit.prevent="run('find')"
        >
          <label class="field">
            <span>{{ t('git.targetName') }}</span>
            <input
              v-model="query"
              class="app-control"
              :disabled="!!pending"
              placeholder="owner/repo"
              @input="external = ''; repos = []; searched = false"
            >
          </label>
          <AppButton
            type="submit"
            variant="secondary"
            :disabled="!!pending || !query.trim()"
            :pending="pending === 'find'"
          >
            {{ t('git.findRepo') }}
          </AppButton>
          <p
            v-if="searched && !repos.length"
            class="summary"
          >
            {{ t('git.noMatch') }}
          </p>
          <label
            v-if="repos.length"
            class="field"
            for="switch-repo"
          >
            <span>{{ t('git.targetName') }}</span>
            <AppSelect
              id="switch-repo"
              v-model="external"
              :label="t('git.targetName')"
              :disabled="!!pending"
              :options="[{ value: '', label: t('ux.choose') }, ...repos.map(i => ({ value: i.external_id, label: (i.full_name || i.owner + '/' + i.name) + ' · ' + i.external_id }))]"
            />
          </label>
        </form>
      </template>
      <template v-if="preview">
        <div>{{ preview.from }} → <strong>{{ preview.to }}</strong></div>
        <div class="switch-refs">
          <div
            v-for="(sha, name) in preview.tips"
            :key="name"
          >
            <strong>{{ name }}</strong> <span v-if="preview.protected_refs.includes(String(name))">· {{ t('git.protectedSource') }}</span>
            <code>{{ sha }}</code>
          </div>
        </div>
        <label><input
          v-model="approved"
          type="checkbox"
          :disabled="!!pending"
        > {{ t('git.trustSource') }}</label>
      </template>
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          :disabled="pending === 'apply'"
          @click="emit('close')"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          v-if="!preview && targets.length"
          :pending="pending === 'check'"
          :disabled="!!pending || !external"
          @click="run('check')"
        >
          {{ t('git.compareSource') }}
        </AppButton>
        <AppButton
          v-if="preview"
          :pending="pending === 'apply'"
          :disabled="!approved || !!pending"
          @click="run('apply')"
        >
          {{ label }}
        </AppButton>
      </div>
    </div>
  </AppModal>
</template>

<style scoped>
.switch-form, form, .switch-refs { display: grid; gap: 12px; min-width: 0; overflow-wrap: anywhere; }
.switch-form > *, form > * { min-width: 0; }
.switch-refs { max-height: 28vh; overflow: auto; }
.switch-refs code { display: block; white-space: normal; }
</style>
