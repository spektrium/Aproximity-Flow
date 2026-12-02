<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppModal from '../components/AppModal.vue'
import { palette } from './catalog'

const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const router = useRouter()
const query = ref('')
const matches = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return palette.filter((item) => t(item.titleKey).toLowerCase().includes(needle))
})

watch(open, (value) => {
  if (value) query.value = ''
})

async function choose(path: string) {
  open.value = false
  await router.push(path)
}
</script>

<template>
  <AppModal
    :open="open"
    :title="t('preview.search')"
    @update:open="open = $event"
  >
    <label
      class="field"
      for="screen-search"
    >
      <span>{{ t('preview.searchLabel') }}</span>
      <input
        id="screen-search"
        v-model="query"
        type="search"
      >
    </label>
    <p v-if="matches.length === 0">
      {{ t('preview.searchEmpty') }}
    </p>
    <ul
      v-else
      class="screen-index"
    >
      <li
        v-for="item in matches"
        :key="item.path"
      >
        <button
          type="button"
          class="btn"
          data-variant="ghost"
          @click="choose(item.path)"
        >
          {{ t(item.titleKey) }}
        </button>
      </li>
    </ul>
  </AppModal>
</template>
