<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import AppButton from './components/AppButton.vue'
import AppShell, { type ShellItem } from './layouts/AppShell.vue'
import { useShellChrome } from './composables/shell'
import { useSessionStore } from './stores/session'

const { t } = useShellChrome()
const session = useSessionStore()
const { user, bootstrapRequired } = storeToRefs(session)
const router = useRouter()
const loggingOut = ref(false)

onMounted(() => {
  void session.load()
})

const items = computed(() => {
  const workspace = t('shell.workspace')
  const account = t('nav.account')
  const list: ShellItem[] = [{ to: '/', label: t('shell.system'), group: workspace }]
  if (user.value) {
    list.push(
      { to: '/organizations', label: t('nav.organizations'), group: workspace },
      { to: '/projects', label: t('nav.projects'), group: workspace },
      { to: '/configuration', label: t('nav.configuration'), group: workspace },
      { to: '/pipelines', label: t('nav.pipelines'), group: workspace },
      { to: '/runners', label: t('nav.runners'), group: workspace },
      { to: '/profile', label: t('nav.profile'), group: account },
    )
    if (user.value.platform_role === 'admin') {
      list.push({ to: '/admin/users', label: t('nav.users'), group: account })
    }
  } else {
    list.push({ to: '/login', label: t('nav.login'), group: account })
    if (bootstrapRequired.value) list.push({ to: '/setup', label: t('nav.setup'), group: account })
  }
  return list
})

async function logout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    await session.logout()
    await router.push('/login')
  } finally {
    loggingOut.value = false
  }
}
</script>

<template>
  <AppShell :items="items">
    <template #tools>
      <span v-if="user">{{ user.display_name }}</span>
      <AppButton
        v-if="user"
        variant="ghost"
        :pending="loggingOut"
        @click="logout"
      >
        {{ t('nav.logout') }}
      </AppButton>
    </template>
    <RouterView />
  </AppShell>
</template>
