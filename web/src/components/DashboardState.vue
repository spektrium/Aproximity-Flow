<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import SkeletonBlock from './SkeletonBlock.vue'
defineProps<{ state: string }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <SkeletonBlock v-if="state === 'loading'" />
  <div
    v-else-if="state"
    role="alert"
    class="dashboard-empty"
  >
    {{ state === '403' ? t('dashboard.denied') : t('dashboard.unavailable') }}
    <span class="caption">{{ /^\d+$/.test(state) ? 'HTTP ' + state : t('dashboard.' + state) }}</span>
    <button
      class="btn"
      type="button"
      @click="$emit('retry')"
    >
      {{ t('status.refresh') }}
    </button>
  </div>
  <slot v-else />
</template>
