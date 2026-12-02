<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { featureForPath } from '../features/paths'
import { useSystemStore } from '../stores/system'

const route = useRoute()
const { t } = useI18n()
const store = useSystemStore()

onMounted(() => {
  if (store.features.length === 0 && !store.pending) {
    void store.load()
  }
})

const featureID = computed(() => featureForPath(route.path))
const feature = computed(() => store.features.find((item) => item.id === featureID.value) ?? null)
const enabled = computed(() => feature.value?.enabled === true)
</script>

<template>
  <section>
    <ol class="crumbs">
      <li>{{ t('shell.workspace') }}</li>
      <li aria-current="page">
        {{ t('unavailable.title') }}
      </li>
    </ol>
    <h1>{{ t('unavailable.title') }}</h1>
    <p class="summary">
      {{ enabled ? t('unavailable.screen') : t('unavailable.capability') }}
    </p>
    <p
      v-if="featureID"
      class="caption mono"
    >
      {{ featureID }}
    </p>
    <p>
      <RouterLink
        class="back"
        to="/"
      >{{ t('unavailable.back') }}</RouterLink>
    </p>
  </section>
</template>
