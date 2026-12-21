<script setup lang="ts">
defineProps<{ title: string; summary?: string }>()
</script>

<template>
  <header class="page-head">
    <div>
      <h1>{{ title }}</h1>
      <p
        v-if="summary"
        class="summary"
      >
        {{ summary }}
      </p>
    </div>
    <div
      v-if="$slots.default"
      class="ux-tools"
    >
      <slot />
    </div>
  </header>
</template>
