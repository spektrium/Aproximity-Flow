<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import DataTable from '../components/DataTable.vue'
import FormField from '../components/FormField.vue'
import { apiCode, createOrganization, fieldNames, listOrganizations, type Organization } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const route = useRoute()
const orgBase = () => route.path.startsWith('/admin') ? '/admin/organizations' : '/organizations'
const items = ref<Organization[]>([])
const name = ref('')
const pending = ref(false)
const error = ref('')
const fields = ref<Record<string, string>>({})

onMounted(() => {
  void refresh()
})

async function refresh() {
  error.value = ''
  try {
    const result = await listOrganizations()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}

async function submit() {
  if (pending.value) return
  pending.value = true
  fields.value = {}
  try {
    const result = await createOrganization(session.csrf, name.value)
    if (result.status === 201) {
      name.value = ''
      await Promise.all([refresh(), workspace.load()])
      if (result.body?.id) workspace.select(result.body.id)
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
    <section :aria-busy="pending">
      <header class="page-head">
        <div>
          <h1>{{ t('identity.orgsTitle') }}</h1>
          <p class="summary">
            {{ t('identity.orgsSummary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <form
        class="panel form-row"
        @submit.prevent="submit"
      >
        <FormField
          :label="t('identity.orgName')"
          name="org-name"
          :error="fields.name"
        >
          <input
            id="org-name"
            v-model="name"
            required
          >
        </FormField>
        <AppButton
          type="submit"
          :pending="pending"
        >
          {{ t('identity.createOrg') }}
        </AppButton>
      </form>
      <p
        v-if="items.length === 0"
        class="summary"
      >
        {{ t('identity.noOrgs') }}
      </p>
      <DataTable
        v-else
        link-key="name"
        :columns="[
          { key: 'name', label: t('identity.orgName') },
          { key: 'slug', label: t('identity.slug') },
          { key: 'role', label: t('identity.role') },
        ]"
        :rows="items.map((item) => ({
          id: item.id,
          href: `${orgBase()}/${item.id}`,
          cells: { name: item.name, slug: item.slug, role: t(`identity.roles.${item.role}`) },
        }))"
      />
    </section>
  </AuthGate>
</template>
