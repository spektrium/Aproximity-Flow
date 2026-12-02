<script setup lang="ts">
import AppIcon from './AppIcon.vue'
withDefaults(defineProps<{
  type?: 'button' | 'submit'
  variant?: 'primary' | 'secondary' | 'outline' | 'danger' | 'ghost'
  pending?: boolean
  disabled?: boolean
  pressed?: boolean
}>(), {
  type: 'button', variant: 'primary', pending: false, disabled: false, pressed: undefined,
})
</script>

<template>
  <button
    :type="type"
    class="btn"
    :data-variant="variant"
    :data-pending="pending"
    :disabled="disabled || pending"
    :aria-busy="pending || undefined"
    :aria-pressed="pressed"
  >
    <span class="btn-label"><slot /></span>
    <AppIcon
      v-if="pending"
      class="btn-spinner"
      name="loading"
    />
  </button>
</template>
