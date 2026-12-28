<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppSelect from './AppSelect.vue'
import type { Project } from '../api/identity'

defineProps<{ items: Project[] }>()
const router = useRouter()
const { t, locale } = useI18n()
</script>

<template>
  <label class="field admin-filter">
    {{ t('engine.project') }}
    <AppSelect
      model-value=""
      :label="t('engine.project')"
      :options="[{ value: '', label: locale === 'ru' ? 'Выберите проект' : 'Select a project' }, ...items.map(item => ({ value: item.id, label: item.organization_name + ' / ' + item.name }))]"
      @update:model-value="value => value && router.push({ query: { project: value } })"
    />
  </label>
</template>
