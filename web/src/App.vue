<script setup lang="ts">
import { computed } from 'vue'
import { RouterView } from 'vue-router'
import AppShell from './layouts/AppShell.vue'
import { useShellChrome } from './composables/shell'

const { t } = useShellChrome()
const items = computed(() => [{ to: '/', label: t('shell.system') }])
</script>

<template>
  <AppShell :items="items">
    <RouterView />
  </AppShell>
</template>
