<script setup lang="ts">
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'

defineProps<{
  open: boolean
  title: string
  description?: string
  variant?: 'modal' | 'drawer'
}>()
defineEmits<{ 'update:open': [boolean] }>()
</script>

<template>
  <DialogRoot
    :open="open"
    @update:open="$emit('update:open', $event)"
  >
    <DialogPortal>
      <DialogOverlay class="modal-overlay" />
      <DialogContent
        class="modal-content"
        :data-variant="variant ?? 'modal'"
      >
        <DialogTitle class="modal-title">
          {{ title }}
        </DialogTitle>
        <DialogDescription
          v-if="description"
          class="summary"
        >
          {{ description }}
        </DialogDescription>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
