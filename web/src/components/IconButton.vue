<script setup lang="ts">
import AppIcon from './AppIcon.vue'
defineProps<{ icon: string; size?: 'xs' | 'sm' | 'md' | 'lg'; label: string; disabled?: boolean; pressed?: boolean; pending?: boolean }>()
</script>

<template>
  <button
    type="button"
    class="icon-button"
    :data-size="size"
    :aria-label="label"
    :title="label"
    :disabled="disabled || pending"
    :aria-pressed="pressed"
    :aria-busy="pending || undefined"
  >
    <AppIcon
      :name="pending ? 'loading' : icon"
      :class="{ 'spin-icon': pending }"
    />
  </button>
</template>
