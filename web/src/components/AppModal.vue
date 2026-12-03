<script setup lang="ts">
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import AppIcon from './AppIcon.vue'

defineProps<{
  open: boolean
  title: string
  description?: string
  variant?: 'modal' | 'drawer' | 'panel'
}>()
defineEmits<{ 'update:open': [boolean] }>()
</script>

<template>
  <DialogRoot
    :open="open"
    @update:open="$emit('update:open', $event)"
  >
    <DialogPortal>
      <DialogOverlay
        class="modal-overlay"
        :data-variant="variant ?? 'modal'"
      />
      <DialogContent
        class="modal-content"
        :data-variant="variant ?? 'modal'"
      >
        <DialogClose
          v-if="variant === 'drawer'"
          class="icon-button drawer-close"
          :aria-label="$t('shell.close')"
          :title="$t('shell.close')"
        >
          <AppIcon name="close" />
        </DialogClose>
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
