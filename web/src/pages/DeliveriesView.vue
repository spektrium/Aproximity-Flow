<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import { apiCode } from '../api/identity'
import { listDeliveries, type GitDelivery } from '../api/git'
import { useIdentityText } from '../composables/identityText'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const items = ref<GitDelivery[]>([])
const error = ref('')
const missing = ref(false)
const loaded = ref(false)

onMounted(async () => {
  const result = await listDeliveries(String(route.params.id))
  loaded.value = true
  if (result.status === 404) {
    missing.value = true
    return
  }
  if (result.status !== 200 || !Array.isArray(result.body?.items)) {
    error.value = errorText(apiCode(result.body) || 'unknown')
    return
  }
  items.value = result.body.items
})
</script>

<template>
  <AuthGate>
    <section>
      <header class="page-head">
        <div>
          <h1>{{ t('git.deliveriesTitle') }}</h1>
          <p class="summary">
            {{ t('git.deliveriesSummary') }}
          </p>
        </div>
        <RouterLink to="/admin/integrations">
          {{ t('git.back') }}
        </RouterLink>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p v-else-if="missing">
        {{ t('git.missing') }}
      </p>
      <p v-else-if="!loaded">
        {{ t('git.loading') }}
      </p>
      <p v-else-if="!items.length">
        {{ t('git.noDeliveries') }}
      </p>
      <table v-else>
        <thead>
          <tr>
            <th>{{ t('git.delivery') }}</th>
            <th>{{ t('git.event') }}</th>
            <th>{{ t('git.detail') }}</th>
            <th>{{ t('git.pipeline') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in items"
            :key="item.id"
          >
            <td class="mono">
              {{ item.delivery_id }}
            </td>
            <td>{{ item.event }}</td>
            <td>{{ item.detail }}</td>
            <td>
              <RouterLink
                v-if="item.pipeline_id"
                :to="`/pipelines/${item.pipeline_id}`"
              >
                {{ item.pipeline_id }}
              </RouterLink>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </AuthGate>
</template>
