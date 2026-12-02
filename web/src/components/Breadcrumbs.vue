<script setup lang="ts">
import { RouterLink } from 'vue-router'

defineProps<{ items: { label: string; to?: string }[] }>()
</script>

<template>
  <nav :aria-label="$t('shell.breadcrumb')">
    <ol class="crumbs">
      <li
        v-for="(item, index) in items"
        :key="`${item.label}-${index}`"
      >
        <RouterLink
          v-if="item.to && index < items.length - 1"
          :to="item.to"
        >
          {{ item.label }}
        </RouterLink>
        <span v-else>{{ item.label }}</span>
      </li>
    </ol>
  </nav>
</template>
