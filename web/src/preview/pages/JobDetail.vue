<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import Breadcrumbs from '../../components/Breadcrumbs.vue'
import EmptyState from '../../components/EmptyState.vue'
import StatusBadge from '../../components/StatusBadge.vue'
import { usePreviewStore } from '../store'

const route = useRoute()
const { t } = useI18n()
const store = usePreviewStore()
const { run } = storeToRefs(store)
const job = computed(() => run.value.jobs.find((item) => item.id === route.params.id))
</script>

<template>
  <Breadcrumbs :items="[{ label: t('preview.screens.jobs'), to: '/jobs' }, { label: job?.name ?? t('preview.screens.job') }]" />
  <EmptyState v-if="!job" />
  <article v-else>
    <header class="title-row">
      <h1>{{ job.name }}</h1>
      <StatusBadge :status="job.status" />
    </header>
    <dl class="meta-row">
      <div><dt>{{ t('preview.columns.pipeline') }}</dt><dd>#{{ run.number }}</dd></div>
      <div><dt>{{ t('preview.screens.runner') }}</dt><dd>{{ job.agent }}</dd></div>
      <div><dt>{{ t('preview.meta.duration') }}</dt><dd>{{ job.duration }}</dd></div>
    </dl>
    <h2>{{ t('preview.log') }}</h2>
    <pre class="log-view">{{ job.log || t('preview.logEmpty') }}</pre>
  </article>
</template>
