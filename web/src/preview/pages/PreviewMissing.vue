<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <h1>{{ t('preview.missing') }}</h1>
  <RouterLink
    class="back"
    to="/"
  >
    {{ t('preview.backHome') }}
  </RouterLink>
</template>
