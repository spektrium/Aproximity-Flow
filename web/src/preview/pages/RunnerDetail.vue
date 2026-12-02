<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Breadcrumbs from '../../components/Breadcrumbs.vue'
import EmptyState from '../../components/EmptyState.vue'
import StatusBadge from '../../components/StatusBadge.vue'

const route = useRoute()
const { t } = useI18n()
const known = computed(() => route.params.id === 'local-1')
</script>

<template>
  <Breadcrumbs :items="[{ label: t('preview.screens.runners'), to: '/runners' }, { label: known ? 'local-1' : t('preview.screens.runner') }]" />
  <EmptyState v-if="!known" />
  <article v-else>
    <header class="title-row">
      <h1>local-1</h1>
      <StatusBadge status="online" />
    </header>
    <dl class="meta-row">
      <div><dt>{{ t('preview.columns.labels') }}</dt><dd>docker, linux</dd></div>
      <div><dt>{{ t('preview.columns.job') }}</dt><dd><RouterLink to="/jobs/test">test</RouterLink></dd></div>
    </dl>
  </article>
</template>
