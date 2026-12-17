<script setup lang="ts">
import { computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AccessDenied from './pages/AccessDenied.vue'
import { isUser } from './api/identity'
import AppShell from './layouts/AppShell.vue'
import AuthLayout from './layouts/AuthLayout.vue'
import { useShellChrome } from './composables/shell'
import { safeNext } from './composables/identityText'
import { getJSON, onUnauthorized } from './api/client'
import { useSessionStore } from './stores/session'

useShellChrome()
const session = useSessionStore()
const router = useRouter()
const route = useRoute()
const auth = computed(() => route.name === 'login' || route.name === 'setup')

watch(() => session.user, user => {
  if (user) sessionStorage.setItem('aflow.signedIn', '1')
  else if (session.ready) sessionStorage.removeItem('aflow.signedIn')
  onUnauthorized(user ? () => session.expire() : undefined)
}, { immediate: true, flush: 'sync' })

watch([() => session.ready, () => session.user, () => route.fullPath], () => {
  if (!session.ready || !route.matched.length) return
  if (session.user && auth.value) {
    void router.replace(safeNext(route.query.next))
  } else if (!session.user && !auth.value) {
    const next = safeNext(route.fullPath)
    void router.replace({ name: 'login', query: next === '/' ? {} : { next } })
  }
}, { immediate: true })

async function checkSession() {
  const user = session.user
  if (!user) return
  const result = await getJSON<{user: unknown}>('/api/v1/auth/me').catch(() => undefined)
  if (session.user === user && result?.status === 200 && isUser(result.body.user)) {
    if (result.body.user.id !== user.id) session.expire()
    else session.adopt(result.body.user)
  }
}

let timer: number
onMounted(() => {
  void session.load()
  window.addEventListener('focus', checkSession)
  timer = window.setInterval(checkSession, 60000)
})
onUnmounted(() => {
  window.clearInterval(timer)
  onUnauthorized(undefined)
  window.removeEventListener('focus', checkSession)
})
</script>

<template>
  <AppShell v-if="session.user && !auth">
    <AccessDenied v-if="route.meta.permission && !session.can(String(route.meta.permission))" />
    <RouterView
      v-else
      :key="[session.user.id, route.name, route.query.project, route.params.id, route.params.group, route.query.user].join('/')"
    />
  </AppShell>
  <AuthLayout v-else-if="!session.user">
    <RouterView v-if="auth && session.ready && !session.failure" />
  </AuthLayout>
</template>
