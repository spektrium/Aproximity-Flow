<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppButton from './AppButton.vue'

defineProps<{ pending?: boolean; message?: string }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <div
    class="alert"
    role="alert"
  >
    <div>
      <h2>{{ t('preview.errorTitle') }}</h2>
      <p>{{ message ?? t('preview.errorBody') }}</p>
    </div>
    <AppButton
      variant="secondary"
      :pending="pending"
      @click="$emit('retry')"
    >
      {{ t('preview.actions.tryAgain') }}
    </AppButton>
  </div>
</template>
