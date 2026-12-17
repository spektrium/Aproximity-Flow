<script setup lang="ts">
import { computed } from 'vue'
import { storeToRefs } from 'pinia'
import SkeletonBlock from './SkeletonBlock.vue'
import { useSessionStore } from '../stores/session'

const props = defineProps<{ admin?: boolean }>()
const session = useSessionStore()
const { ready, user } = storeToRefs(session)

const forbidden = computed(() => Boolean(props.admin && user.value && !session.can('platform.admin.access')))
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
