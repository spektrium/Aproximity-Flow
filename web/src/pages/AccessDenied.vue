<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router'
import AppButton from '../components/AppButton.vue'
const route = useRoute()
const router = useRouter()
function leave() {
  const previous = window.history.state?.back
  if (typeof previous === 'string' && previous !== route.fullPath) router.back()
  else void router.push('/projects')
}
</script>
<template>
  <section class="card">
    <h1>{{ $t('access.denied') }}</h1>
    <p class="summary">
      {{ $t('access.contact') }}
    </p>
    <div class="dashboard-actions">
      <AppButton
        variant="secondary"
        @click="leave"
      >
        {{ $t('access.back') }}
      </AppButton>
      <RouterLink
        class="btn"
        to="/projects"
      >
        {{ $t('nav.projects') }}
      </RouterLink>
      <RouterLink
        class="btn"
        data-variant="primary"
        to="/"
      >
        {{ $t('access.return') }}
      </RouterLink>
    </div>
  </section>
</template>
