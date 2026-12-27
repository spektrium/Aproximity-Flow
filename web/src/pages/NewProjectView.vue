<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import FormField from '../components/FormField.vue'
import PageHeader from '../components/PageHeader.vue'
import { apiCode, createProject, fieldNames } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const router = useRouter()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const name = ref('')
const organizationID = ref('')
const pending = ref(false)
const error = ref('')
const fields = ref<Record<string, string>>({})
const manageable = computed(() => workspace.manageable)
const target = computed(() => {
  if (manageable.value.length === 1) return manageable.value[0]
  return manageable.value.find(item => item.id === organizationID.value)
})

async function submit() {
  if (pending.value || !name.value.trim()) return
  if (!target.value) {
    error.value = t('ux05.chooseOrgToContinue')
    return
  }
  pending.value = true
  error.value = ''
  fields.value = {}
  try {
    const result = await createProject(session.csrf, target.value.id, name.value.trim())
    if (result.status === 201 && result.body?.id) {
      workspace.bumpProjects()
      await router.push({ name: 'project', params: { id: result.body.id } })
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
    for (const field of fieldNames(result.body)) fields.value[field] = fieldText(field)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AuthGate>
    <section>
      <PageHeader
        :title="t('dashboard.newProject')"
        :summary="t('ux05.createProjectSummary')"
      />
      <p
        v-if="workspace.ready && !manageable.length"
        class="card dashboard-empty"
      >
        {{ t('ux05.createProjectDenied') }}
      </p>
      <form
        v-else
        class="card form-stack"
        @submit.prevent="submit"
      >
        <p
          v-if="error"
          class="alert"
          role="alert"
        >
          {{ error }}
        </p>
        <FormField
          v-if="manageable.length > 1"
          name="organization"
          :label="t('ux05.chooseOrganization')"
          :error="!organizationID ? t('ux05.chooseOrgToContinue') : ''"
        >
          <select
            id="organization"
            v-model="organizationID"
            class="app-control"
            required
            :aria-label="t('ux05.chooseOrganization')"
          >
            <option value="">
              {{ t('ux05.chooseOrganization') }}
            </option>
            <option
              v-for="item in manageable"
              :key="item.id"
              :value="item.id"
            >
              {{ item.name }}
            </option>
          </select>
        </FormField>
        <FormField
          name="project-name"
          :label="t('identity.projectName')"
          :error="fields.name"
        >
          <input
            id="project-name"
            v-model="name"
            class="app-control"
            required
            maxlength="80"
            :aria-label="t('identity.projectName')"
          >
        </FormField>
        <AppButton
          type="submit"
          :pending="pending"
          :disabled="!name.trim() || (manageable.length > 1 && !organizationID)"
        >
          {{ t('dashboard.newProject') }}
        </AppButton>
      </form>
    </section>
  </AuthGate>
</template>
