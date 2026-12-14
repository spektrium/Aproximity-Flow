<script setup lang="ts">
import { onMounted } from 'vue'
import AppShell from './layouts/AppShell.vue'
import { useShellChrome } from './composables/shell'
import { useSessionStore } from './stores/session'

useShellChrome()
const session = useSessionStore()

onMounted(() => {
  void session.load()
})
</script>

<template>
  <AppShell>
    <RouterView :key="String($route.query.project || $route.params.id || '')" />
  </AppShell>
</template>
