<script setup lang="ts">
import { useRouter } from 'vue-router'
import AppButton from '../components/AppButton.vue'
const router = useRouter()
</script>
<template>
  <section class="card">
    <h1>{{ $t('access.denied') }}</h1>
    <p class="summary">
      {{ $t('access.contact') }}
    </p>
    <AppButton
      variant="secondary"
      @click="router.back()"
    >
      {{ $t('access.back') }}
    </AppButton>
    <RouterLink
      class="btn"
      to="/"
    >{{ $t('access.return') }}</RouterLink>
  </section>
</template>
