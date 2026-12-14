<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { Project } from '../api/identity'

defineProps<{ items: Project[] }>()
const router = useRouter()
const { t, locale } = useI18n()
</script>

<template>
  <label class="field admin-filter">
    {{ t('engine.project') }}
    <select
      class="app-control"
      @change="router.push({ query: { project: ($event.target as HTMLSelectElement).value } })"
    >
      <option
        value=""
        disabled
        selected
      >{{ locale === 'ru' ? 'Выберите проект' : 'Select a project' }}</option>
      <option
        v-for="item in items"
        :key="item.id"
        :value="item.id"
      >{{ item.organization_name }} / {{ item.name }}</option>
    </select>
  </label>
</template>
