<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import DataTable from '../components/DataTable.vue'
import { apiCode, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'

const { t } = useI18n()
const { errorText } = useIdentityText()
const items = ref<Project[]>([])
const error = ref('')

onMounted(() => {
  void refresh()
})

async function refresh() {
  error.value = ''
  try {
    const result = await listProjects()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  }
}
</script>

<template>
  <AuthGate>
    <section>
      <header class="page-head">
        <div>
          <h1>{{ t('identity.projectsTitle') }}</h1>
          <p class="summary">
            {{ t('identity.projectsSummary') }}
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
      <p
        v-if="items.length === 0 && !error"
        class="summary"
      >
        {{ t('identity.noProjects') }}
      </p>
      <DataTable
        v-else
        link-key="name"
        :columns="[
          { key: 'name', label: t('identity.projectName') },
          { key: 'organization', label: t('identity.organization') },
          { key: 'role', label: t('identity.role') },
        ]"
        :rows="items.map((item) => ({
          id: item.id,
          href: `/projects/${item.id}/settings`,
          cells: {
            name: item.name,
            organization: item.organization_name,
            role: t(`identity.roles.${item.role}`),
          },
        }))"
      />
    </section>
  </AuthGate>
</template>
