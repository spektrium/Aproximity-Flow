<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import StatusIcon from './StatusIcon.vue'

const props = defineProps<{ status: string; label?: string }>()
const { t, te } = useI18n()

const tones: Record<string, string> = {
  success: 'success',
  succeeded: 'success',
  failure: 'failure',
  failed: 'failure',
  running: 'running',
  leased: 'running',
  pending: 'pending',
  queued: 'pending',
  ready: 'pending',
  created: 'pending',
  blocked: 'pending',
  manual: 'manual',
  canceled: 'canceled',
  skipped: 'canceled',
  unknown: 'pending',
  lost: 'pending',
  online: 'success',
  offline: 'canceled',
  draining: 'pending',
  invited: 'pending',
  active: 'success',
  paused: 'canceled',
  revoked: 'failure',
  disabled: 'canceled',
}

const tone = computed(() => tones[props.status] ?? 'canceled')
const text = computed(() => {
  if (props.label) return props.label
  for (const key of [`engine.state.${props.status}`, `runners.state.${props.status}`, `preview.jobStatus.${props.status}`]) {
    if (te(key)) return t(key)
  }
  return props.status
})
</script>

<template>
  <span
    class="badge"
    :data-tone="tone"
  >
    <StatusIcon
      :status="status"
      :size="10"
    />{{ text }}
  </span>
</template>
