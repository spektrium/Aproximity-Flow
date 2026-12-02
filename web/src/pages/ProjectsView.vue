<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '../components/AppIcon.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import AuthGate from '../components/AuthGate.vue'
import DataTable from '../components/DataTable.vue'
import { apiCode, canManage, listProjects, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'

import { useWorkspaceStore } from '../stores/workspace'

const { t } = useI18n()
const { errorText } = useIdentityText()
const items = ref<Project[]>([])
const workspace = useWorkspaceStore()
const visible = computed(() => items.value.filter(item => item.organization_id === workspace.selected))
const loading = ref(true)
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
  } finally {
    loading.value = false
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
        <RouterLink
          v-if="canManage(workspace.organization?.role ?? '')"
          class="btn"
          data-variant="primary"
          :to="{ name: 'organization', params: { id: workspace.selected }, hash: '#project-name' }"
        >
          <AppIcon name="plus" />{{ t('dashboard.newProject') }}
        </RouterLink>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <SkeletonBlock v-if="loading || !workspace.ready" />
      <p
        v-else-if="visible.length === 0 && !error"
        class="summary"
      >
        {{ t('identity.noProjects') }}
      </p>
      <DataTable
        v-else-if="visible.length"
        link-key="name"
        :columns="[
          { key: 'name', label: t('identity.projectName') },
          { key: 'organization', label: t('identity.organization') },
          { key: 'role', label: t('identity.role') },
        ]"
        :rows="visible.map((item) => ({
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
