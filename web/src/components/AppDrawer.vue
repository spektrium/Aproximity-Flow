<script setup lang="ts">
import AppModal from './AppModal.vue'

defineProps<{
  open: boolean
  title: string
  description?: string
}>()
defineEmits<{ 'update:open': [boolean] }>()
</script>

<template>
  <AppModal
    variant="drawer"
    :open="open"
    :title="title"
    :description="description"
    @update:open="$emit('update:open', $event)"
  >
    <slot />
  </AppModal>
</template>
