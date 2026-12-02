<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import AppShell from '../layouts/AppShell.vue'
import { useShellChrome } from '../composables/shell'
import { navigation } from './catalog'
import { previewBuildMarker } from './marker'
import PreviewSearch from './PreviewSearch.vue'
import { usePreviewStore } from './store'
import { useExampleView } from './view'

const route = useRoute()
const router = useRouter()
const { t } = useShellChrome()
const store = usePreviewStore()
const { role } = storeToRefs(store)
const { view } = useExampleView()
const searchOpen = ref(false)
const bare = computed(() => route.meta.bare === true)
const items = computed(() => navigation.map((item) => ({
  to: item.to,
  label: t(item.labelKey),
  group: t(`preview.groups.${item.group}`),
})))

function onKey(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    searchOpen.value = true
  }
}

async function setView(event: Event) {
  const value = (event.target as HTMLSelectElement).value
  const query = { ...route.query }
  if (value === 'ready') delete query.view
  else query.view = value
  await router.replace({ query })
}

onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <AppShell
    :items="items"
    :bare="bare"
  >
    <template #tools>
      <button
        type="button"
        class="search-button"
        @click="searchOpen = true"
      >
        {{ t('preview.search') }}
      </button>
    </template>
    <template #banner>
      <div
        class="preview-banner"
        :data-build="previewBuildMarker"
      >
        <span>{{ t('preview.banner') }}</span>
        <label>
          {{ t('preview.role') }}
          <select
            :value="role"
            @change="store.setRole(($event.target as HTMLSelectElement).value === 'reader' ? 'reader' : 'operator')"
          >
            <option value="operator">{{ t('preview.operator') }}</option>
            <option value="reader">{{ t('preview.reader') }}</option>
          </select>
        </label>
        <label>
          {{ t('preview.view') }}
          <select
            :value="view"
            @change="setView"
          >
            <option value="ready">{{ t('preview.states.ready') }}</option>
            <option value="loading">{{ t('preview.states.loading') }}</option>
            <option value="empty">{{ t('preview.states.empty') }}</option>
            <option value="error">{{ t('preview.states.error') }}</option>
            <option value="forbidden">{{ t('preview.states.forbidden') }}</option>
          </select>
        </label>
      </div>
    </template>
    <RouterView />
  </AppShell>
  <PreviewSearch v-model:open="searchOpen" />
</template>
