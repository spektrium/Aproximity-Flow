<script setup lang="ts">
import AppIcon from './AppIcon.vue'
withDefaults(defineProps<{
  size?: 'xs' | 'sm' | 'md' | 'lg'
  type?: 'button' | 'submit'
  variant?: 'primary' | 'secondary' | 'outline' | 'danger' | 'ghost'
  pending?: boolean
  disabled?: boolean
  pressed?: boolean
}>(), {
  size: 'md', type: 'button', variant: 'primary', pending: false, disabled: false, pressed: undefined,
})
</script>

<template>
  <button
    :type="type"
    class="btn"
    :data-size="size"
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
