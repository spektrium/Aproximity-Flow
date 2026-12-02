<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import LogPanel from '../components/LogPanel.vue'
import { getJob, type JobDetail } from '../api/logs'
import { apiCode } from '../api/identity'
import { useIdentityText } from '../composables/identityText'

const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const job = ref<JobDetail | null>(null)
const missing = ref(false)
const error = ref('')

onMounted(() => {
  void load()
})

async function load() {
  const result = await getJob(String(route.params.id))
  if (result.status === 404) {
    missing.value = true
    return
  }
  if (result.status !== 200 || !result.body?.id) {
    error.value = errorText(apiCode(result.body) || 'unknown')
    return
  }
  job.value = result.body
}
</script>

<template>
  <AuthGate>
    <section>
      <p
        v-if="missing"
        class="summary"
      >
        {{ t('logs.missing') }}
      </p>
      <p
        v-else-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <template v-else-if="job">
        <header class="page-head">
          <div>
            <h1>{{ job.name }}</h1>
            <p class="summary">
              {{ t(`engine.state.${job.status}`) }}
            </p>
          </div>
        </header>
        <LogPanel :attempts="job.attempts" />
      </template>
    </section>
  </AuthGate>
</template>
