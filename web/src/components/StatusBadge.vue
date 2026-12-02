<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ status: string; label?: string }>()
const { t } = useI18n()

const tones: Record<string, string> = {
  success: 'success',
  failure: 'failure',
  running: 'running',
  pending: 'pending',
  canceled: 'canceled',
  skipped: 'canceled',
  blocked: 'pending',
  online: 'success',
  offline: 'failure',
  draining: 'pending',
  invited: 'pending',
  active: 'success',
  paused: 'canceled',
}

const tone = computed(() => tones[props.status] ?? 'canceled')
const text = computed(() => props.label ?? t(`preview.jobStatus.${props.status}`))
</script>

<template>
  <span
    class="badge"
    :data-tone="tone"
  >{{ text }}</span>
</template>
