<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode } from '../api/identity'
import { listDeliveries, type GitDelivery } from '../api/git'
import { useIdentityText } from '../composables/identityText'

const { t, te, locale } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const items = ref<GitDelivery[]>([])
const error = ref('')
const pending = ref(false)
let request = 0

function outcome(code: string) {
  const key = `git.outcomes.${code}`
  return te(key) ? t(key) : code
}

function date(value: string) {
  return new Date(value).toLocaleString(locale.value)
}

async function refresh() {
  const id = ++request
  pending.value = true
  error.value = ''
  try {
    const result = await listDeliveries(String(route.params.id))
    if (id !== request) return
    if (result.status === 404) error.value = t('git.missing')
    else if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      error.value = errorText(apiCode(result.body) || 'unknown')
    } else items.value = result.body.items
  } catch {
    if (id === request) error.value = errorText('network')
  } finally {
    if (id === request) pending.value = false
  }
}

watch(() => route.params.id, () => {
  items.value = []
  void refresh()
}, { immediate: true })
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
        <div class="delivery-actions">
          <RouterLink to="/integrations">{{ t('git.back') }}</RouterLink>
          <AppButton
            size="sm"
            variant="secondary"
            :pending="pending"
            @click="refresh"
          >
            {{ t('git.reload') }}
          </AppButton>
        </div>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p v-else-if="pending && !items.length">
        {{ t('git.loading') }}
      </p>
      <p v-else-if="!items.length">
        {{ t('git.noDeliveries') }}
      </p>
      <div
        v-else
        class="table-wrap"
      >
        <table class="runner-table receipts">
          <thead>
            <tr>
              <th scope="col">
                {{ t('git.delivery') }}
              </th>
              <th scope="col">
                {{ t('git.revision') }}
              </th>
              <th scope="col">
                {{ t('git.detail') }}
              </th>
              <th scope="col">
                {{ t('git.documents') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="item.id"
            >
              <td>
                <strong>{{ item.provider }} · {{ item.event }}</strong>
                <div class="caption">
                  {{ date(item.created_at) }}
                </div>
                <div class="caption mono">
                  {{ item.delivery_id }}
                </div>
              </td>
              <td>
                <div class="mono">
                  {{ item.ref || '—' }}
                </div>
                <details v-if="item.sha">
                  <summary class="mono">
                    {{ item.sha.slice(0, 12) }}
                  </summary>
                  <div class="caption mono">
                    {{ item.sha }}
                  </div>
                  <div
                    v-if="item.source"
                    class="caption mono"
                  >
                    {{ item.source }}
                  </div>
                </details>
              </td>
              <td>
                <strong :data-state="item.detail">{{ outcome(item.detail) }}</strong>
                <div
                  v-if="item.diagnostic && item.diagnostic !== item.detail"
                  class="caption"
                >
                  {{ outcome(item.diagnostic) }}
                </div>
                <div
                  v-if="item.attempts"
                  class="caption"
                >
                  {{ t('git.attempts', { count: item.attempts }) }} · {{ date(item.updated_at || item.created_at) }}
                </div>
                <div
                  v-if="item.retry_at"
                  class="caption"
                >
                  {{ t('git.retryAt', { time: date(item.retry_at) }) }}
                </div>
              </td>
              <td>
                <ul v-if="item.documents?.length">
                  <li
                    v-for="doc in item.documents"
                    :key="doc.path"
                  >
                    <div class="mono">
                      {{ doc.path }}
                    </div>
                    <RouterLink
                      v-if="doc.pipeline_id"
                      :to="`/pipelines/${doc.pipeline_id}`"
                    >
                      {{ t('git.pipeline') }} · {{ doc.pipeline_id.slice(0, 8) }}
                    </RouterLink>
                    <span
                      v-else
                      :data-state="doc.outcome"
                    >{{ outcome(doc.outcome) }}</span>
                  </li>
                </ul>
                <RouterLink
                  v-else-if="item.pipeline_id"
                  :to="`/pipelines/${item.pipeline_id}`"
                >
                  {{ item.pipeline_id }}
                </RouterLink>
                <span v-else>—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </AuthGate>
</template>

<style scoped>
.delivery-actions { display: flex; align-items: center; gap: 1rem; }
.receipts { width: 100%; table-layout: fixed; min-width: 760px; }
.receipts :is(th, td) { white-space: normal; overflow-wrap: anywhere; vertical-align: top; }
.receipts .mono { font-size: 0.8125rem; white-space: normal; overflow-wrap: anywhere; }
.receipts summary { color: var(--af-primary); cursor: pointer; }
.receipts li + li { margin-top: 0.6rem; }
.receipts [data-state=invalid_document], .receipts [data-state=access_denied] { color: var(--af-error); }
.receipts [data-state=retrying] { color: var(--af-warning); }
</style>
