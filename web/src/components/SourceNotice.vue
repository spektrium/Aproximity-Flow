<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { sourceHref } from '../source'

const props = defineProps<{ offered?: string }>()
const { t } = useI18n()
const href = ref('')

async function resolve() {
  const offered = sourceHref(props.offered)
  if (offered) {
    href.value = offered
    return
  }
  href.value = sourceHref(import.meta.env.VITE_AFLOW_SOURCE_URL)
  if (props.offered !== undefined) return
  try {
    const response = await fetch('/healthz', { headers: { accept: 'application/json' } })
    const body: unknown = await response.json()
    const remote = sourceHref(body && typeof body === 'object' ? (body as { source_url?: unknown }).source_url : undefined)
    if (remote) href.value = remote
  } catch {
    // The build-time URL remains when the probe cannot be read.
  }
}

onMounted(() => {
  void resolve()
})
watch(() => props.offered, () => {
  void resolve()
})
</script>

<template>
  <p
    v-if="href"
    class="caption"
  >
    <a
      :href="href"
      rel="noreferrer"
    >{{ t('status.source') }}</a>
  </p>
</template>
