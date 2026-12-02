<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from './AppButton.vue'
import AppModal from './AppModal.vue'
import FormField from './FormField.vue'
import { apiCode } from '../api/identity'
import { createVariable, deleteVariable, listVariables, type ProjectVariable } from '../api/variables'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const props = defineProps<{ projectId: string; secret: boolean; writable: boolean }>()
const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const items = ref<ProjectVariable[]>([])
const name = ref('')
const value = ref('')
const pending = ref('')
const error = ref('')
const ready = ref(false)
const removeID = ref('')

onMounted(() => {
  void refresh()
})

async function refresh() {
  error.value = ''
  const result = await listVariables(props.projectId)
  ready.value = true
  if (result.status === 200 && Array.isArray(result.body?.items)) {
    items.value = result.body.items.filter((item) => item.protected === props.secret)
    return
  }
  error.value = errorText(apiCode(result.body) || 'unknown')
}

async function create() {
  if (pending.value || !props.writable) return
  pending.value = 'create'
  error.value = ''
  try {
    const result = await createVariable(csrf.value, props.projectId, name.value, value.value, props.secret)
    if (result.status === 201) {
      name.value = ''
      value.value = ''
      await refresh()
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function remove() {
  if (pending.value || !removeID.value) return
  pending.value = 'delete'
  const id = removeID.value
  removeID.value = ''
  try {
    const result = await deleteVariable(csrf.value, props.projectId, id)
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
  <section :aria-busy="pending !== ''">
    <p class="summary">
      {{ secret ? t('variables.secretSummary') : t('variables.summary') }}
    </p>
    <p
      v-if="error"
      class="alert"
      role="alert"
    >
      {{ error }}
    </p>
    <form
      v-if="writable"
      class="form-row"
      @submit.prevent="create"
    >
      <FormField
        :label="t('variables.name')"
        :name="secret ? 'secret-name' : 'variable-name'"
      >
        <input
          :id="secret ? 'secret-name' : 'variable-name'"
          v-model="name"
          autocomplete="off"
          required
          pattern="[A-Z_][A-Z0-9_]{0,63}"
        >
      </FormField>
      <FormField
        :label="t('variables.value')"
        :name="secret ? 'secret-value' : 'variable-value'"
      >
        <input
          :id="secret ? 'secret-value' : 'variable-value'"
          v-model="value"
          :type="secret ? 'password' : 'text'"
          autocomplete="off"
          required
          :minlength="secret ? 8 : 1"
        >
      </FormField>
      <AppButton
        type="submit"
        :pending="pending === 'create'"
      >
        {{ t('variables.save') }}
      </AppButton>
    </form>
    <p
      v-if="!ready"
      class="summary"
    >
      {{ t('git.loading') }}
    </p>
    <p
      v-else-if="items.length === 0"
      class="summary"
    >
      {{ secret ? t('variables.noSecrets') : t('variables.empty') }}
    </p>
    <ul
      v-else
      class="plain-list"
    >
      <li
        v-for="item in items"
        :key="item.id"
      >
        <span class="mono">{{ item.name }}</span>
        <span v-if="!secret">{{ item.value }}</span>
        <span
          v-else
          class="caption"
        >{{ t('variables.hidden') }}</span>
        <AppButton
          v-if="writable"
          variant="danger"
          @click="removeID = item.id"
        >
          {{ t('variables.remove') }}
        </AppButton>
      </li>
    </ul>
    <AppModal
      :open="removeID !== ''"
      :title="t('variables.removeTitle')"
      :description="t('variables.removeBody')"
      @update:open="removeID = $event ? removeID : ''"
    >
      <div class="modal-actions">
        <AppButton
          variant="secondary"
          @click="removeID = ''"
        >
          {{ t('identity.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :pending="pending === 'delete'"
          @click="remove"
        >
          {{ t('variables.remove') }}
        </AppButton>
      </div>
    </AppModal>
  </section>
</template>
