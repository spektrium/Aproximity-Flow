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
import { watch } from 'vue'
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

let opener: HTMLElement | undefined
watch(() => props.open, open => {
  if (open && document.activeElement instanceof HTMLElement) opener = document.activeElement
}, { flush: 'sync' })

function restoreFocus(event: Event) {
  const target = props.returnFocus ?? opener
  if (!target?.isConnected || target === document.body) return
  event.preventDefault()
  target.focus()
}

function preventDismiss(event: Event) {
  if (props.closeDisabled) event.preventDefault()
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
        @escape-key-down="preventDismiss"
        @interact-outside="preventDismiss"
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
