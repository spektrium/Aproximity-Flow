<script setup lang="ts">
withDefaults(defineProps<{
  type?: 'button' | 'submit'
  variant?: 'primary' | 'secondary' | 'danger' | 'ghost'
  pending?: boolean
  disabled?: boolean
}>(), {
  type: 'button',
  variant: 'primary',
  pending: false,
  disabled: false,
})
</script>

<template>
  <button
    :type="type"
    class="btn"
    :data-variant="variant"
    :disabled="disabled || pending"
    :aria-busy="pending ? 'true' : undefined"
  >
    <slot />
  </button>
</template>
