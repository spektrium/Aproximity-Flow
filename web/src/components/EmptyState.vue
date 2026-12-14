<script setup lang="ts">
import { useI18n } from 'vue-i18n'

withDefaults(defineProps<{ title?: string; body?: string }>(), {
  title: '',
  body: '',
})
const { t } = useI18n()
</script>

<template>
  <div class="empty-state">
    <slot name="icon" />
    <h2>{{ title || t('preview.emptyTitle') }}</h2>
    <p>{{ body || t('preview.emptyBody') }}</p>
    <slot />
  </div>
</template>
