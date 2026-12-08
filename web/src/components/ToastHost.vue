<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { storeToRefs } from 'pinia'
import { useToasts } from '../stores/toasts'

const toasts = useToasts()
const { items } = storeToRefs(toasts)
const target = shallowRef<HTMLElement | 'body'>('body')

function placeToasts() {
  target.value = document.fullscreenElement instanceof HTMLElement ? document.fullscreenElement : 'body'
}
onMounted(() => document.addEventListener('fullscreenchange', placeToasts))
onUnmounted(() => document.removeEventListener('fullscreenchange', placeToasts))
</script>

<template>
  <Teleport :to="target">
    <div
      class="toasts"
      aria-live="polite"
    >
      <p
        v-for="item in items"
        :key="item.id"
        class="toast"
        :data-tone="item.tone"
        role="status"
      >
        {{ item.text }}
        <button
          type="button"
          class="toast-dismiss"
          :aria-label="$t('shell.close')"
          @click="toasts.dismiss(item.id)"
        >
          ×
        </button>
      </p>
    </div>
  </Teleport>
</template>
