<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useToasts } from '../stores/toasts'

const toasts = useToasts()
const { items } = storeToRefs(toasts)
</script>

<template>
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
</template>
