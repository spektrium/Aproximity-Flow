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

const props = defineProps<{
  open: boolean
  title: string
  description?: string
  contentClass?: string
  returnFocus?: HTMLElement | null
  closeDisabled?: boolean
  variant?: 'modal' | 'drawer' | 'panel'
}>()
defineEmits<{ 'update:open': [boolean] }>()

function restoreFocus(event: Event) {
  if (!props.returnFocus?.isConnected) return
  event.preventDefault()
  props.returnFocus.focus()
}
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
        :class="contentClass"
        :data-variant="variant ?? 'modal'"
        @close-auto-focus="restoreFocus"
      >
        <DialogClose
          v-if="variant === 'drawer'"
          class="icon-button drawer-close"
          :disabled="closeDisabled"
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
