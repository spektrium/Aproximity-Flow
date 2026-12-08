<script setup lang="ts">
import AppModal from './AppModal.vue'

defineProps<{
  open: boolean
  title: string
  description?: string
  contentClass?: string
  returnFocus?: HTMLElement | null
  closeDisabled?: boolean
}>()
defineEmits<{ 'update:open': [boolean] }>()
</script>

<template>
  <AppModal
    variant="drawer"
    :open="open"
    :title="title"
    :description="description"
    :content-class="contentClass"
    :return-focus="returnFocus"
    :close-disabled="closeDisabled"
    @update:open="$emit('update:open', $event)"
  >
    <slot />
  </AppModal>
</template>
