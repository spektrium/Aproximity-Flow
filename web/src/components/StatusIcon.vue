<script setup lang="ts">
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps<{ status: string; size?: number }>()
const names: Record<string, string> = {
  success: 'check', succeeded: 'check', online: 'check', active: 'check',
  failure: 'close', failed: 'close', revoked: 'close',
  manual: 'play', running: 'refresh', leased: 'refresh',
  canceled: 'slash', skipped: 'chevron', offline: 'slash', paused: 'pause',
  approval_expired: 'close', approval_rejected: 'close', awaiting_approval: 'pause', waiting_lock: 'pause',
  blocked: 'pause', unknown: 'help', lost: 'help',
}
const icon = computed(() => names[props.status] ?? 'clock')
</script>

<template>
  <span
    class="status-icon"
    :data-status="status"
    aria-hidden="true"
  >
    <AppIcon
      :name="icon"
      :size="size ?? 12"
    />
  </span>
</template>
