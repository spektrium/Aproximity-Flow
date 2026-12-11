<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { storeToRefs } from 'pinia'
import { useToasts } from '../stores/toasts'
import AppIcon from './AppIcon.vue'
import IconButton from './IconButton.vue'

const toasts = useToasts()
const { items } = storeToRefs(toasts)
const target = shallowRef<HTMLElement | 'body'>('body')
const icons = { success: 'check', error: 'close', warning: 'health', info: 'help' }

function placeToasts() {
  target.value = document.fullscreenElement instanceof HTMLElement ? document.fullscreenElement : 'body'
}
function resume(event: FocusEvent, id: number) {
  const toast = event.currentTarget as HTMLElement
  if (!toast.matches(':hover') && !toast.contains(event.relatedTarget as Node | null)) toasts.resume(id)
}
onMounted(() => document.addEventListener('fullscreenchange', placeToasts))
onUnmounted(() => document.removeEventListener('fullscreenchange', placeToasts))
</script>

<template>
  <Teleport :to="target">
    <TransitionGroup
      tag="div"
      class="toasts"
      name="toast"
    >
      <div
        v-for="item in items"
        :key="item.id"
        class="toast"
        :data-tone="item.tone"
        @mouseenter="toasts.pause(item.id)"
        @mouseleave="!($event.currentTarget as HTMLElement).matches(':focus-within') && toasts.resume(item.id)"
        @focusin="toasts.pause(item.id)"
        @focusout="resume($event, item.id)"
      >
        <AppIcon :name="icons[item.tone]" />
        <span :role="item.tone === 'error' ? 'alert' : 'status'">{{ item.text }}</span>
        <IconButton
          class="toast-dismiss"
          icon="close"
          size="sm"
          :label="$t('shell.close')"
          @click="toasts.dismiss(item.id)"
        />
      </div>
    </TransitionGroup>
  </Teleport>
</template>
