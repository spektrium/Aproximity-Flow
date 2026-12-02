<script setup lang="ts">
import EmptyState from './EmptyState.vue'
import ErrorState from './ErrorState.vue'
import SkeletonBlock from './SkeletonBlock.vue'

defineProps<{
  view: 'ready' | 'loading' | 'empty' | 'error' | 'forbidden'
  pending?: boolean
}>()
defineEmits<{ retry: [] }>()
</script>

<template>
  <SkeletonBlock v-if="view === 'loading'" />
  <ErrorState
    v-else-if="view === 'error'"
    :pending="pending"
    @retry="$emit('retry')"
  />
  <EmptyState v-else-if="view === 'empty'" />
  <p
    v-else-if="view === 'forbidden'"
    class="summary"
  >
    {{ $t('preview.forbidden') }}
  </p>
  <slot v-else />
</template>
