<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useSessionStore } from '../stores/session'
import DashboardView from './DashboardView.vue'
import SystemStatus from './SystemStatus.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'

const { ready, user } = storeToRefs(useSessionStore())
</script>

<template>
  <SkeletonBlock v-if="!ready" />
  <DashboardView v-else-if="user" />
  <SystemStatus v-else />
</template>
