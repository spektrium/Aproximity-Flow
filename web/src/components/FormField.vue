<script setup lang="ts">
defineProps<{
  label: string
  error?: string
  name: string
}>()
</script>

<template>
  <label
    class="field"
    :for="name"
  >
    <span>{{ label }}</span>
    <slot />
    <span
      v-if="error"
      :id="`${name}-error`"
      class="field-error"
    >{{ error }}</span>
  </label>
</template>
