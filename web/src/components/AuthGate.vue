<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import SkeletonBlock from './SkeletonBlock.vue'
import { useSessionStore } from '../stores/session'

const props = defineProps<{ admin?: boolean }>()
const session = useSessionStore()
const { ready, user } = storeToRefs(session)
const router = useRouter()
const route = useRoute()

watch([ready, user], () => {
  if (!ready.value || user.value) return
  void router.replace({ path: '/login', query: { next: route.fullPath } })
}, { immediate: true })

const forbidden = computed(() => Boolean(props.admin && user.value && user.value.platform_role !== 'admin'))
</script>

<template>
  <SkeletonBlock v-if="!ready" />
  <p
    v-else-if="forbidden"
    class="summary"
  >
    {{ $t('identity.forbidden') }}
  </p>
  <slot v-else-if="user" />
</template>
