<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import AppModal from './AppModal.vue'
import { listProjects, type Project } from '../api/identity'
import { useWorkspaceStore } from '../stores/workspace'

const props = defineProps<{ pages: { to: string; label: string; icon: string }[] }>()
const { t } = useI18n()
const route = useRoute()
const workspace = useWorkspaceStore()
const open = ref(false)
const query = ref('')
const projects = ref<Project[]>([])
const failed = ref(false)
const loading = ref(false)
const trigger = ref<HTMLButtonElement>()
const results = computed(() => {
  const keyword = query.value.trim().toLocaleLowerCase()
  const granted = (permission: string) => projects.value.some(project => project.permissions?.includes(permission) === true)
  const pages = props.pages.filter(page => {
    if (page.to === '/artifacts') return granted('artifact.read')
    if (page.to === '/configuration') return granted('pipeline.read')
    return true
  })
  const items = [...pages, ...projects.value.map(project => ({
    to: `/projects/${project.id}`,
    label: project.name,
    icon: 'folder',
  }))]
  return items.filter(item => item.label.toLocaleLowerCase().includes(keyword)).slice(0, 9)
})
let revision = 0

watch(open, async (show, wasOpen) => {
  const current = ++revision
  if (!show) {
    if (wasOpen) {
      await nextTick()
      trigger.value?.focus()
    }
    return
  }
  query.value = ''
  projects.value = []
  failed.value = false
  loading.value = true
  try {
    const response = await listProjects()
    if (current !== revision) return
    if (response.status !== 200 || !Array.isArray(response.body?.items)) {
      failed.value = true
      return
    }
    projects.value = response.body.items.filter(project => !workspace.selected || project.organization_id === workspace.selected)
  } catch {
    if (current === revision) failed.value = true
  } finally {
    if (current === revision) loading.value = false
  }
})
watch(() => workspace.selected, () => { open.value = false; projects.value = [] })
function move(event: KeyboardEvent, index: number) {
  const links = document.querySelectorAll<HTMLElement>('.global-search-results a')
  const next = index + (event.key === 'ArrowDown' ? 1 : -1)
  if (next < 0) document.querySelector<HTMLInputElement>('.global-search-input input')?.focus()
  else links[next % links.length]?.focus()
}
watch(() => route.fullPath, () => { open.value = false })

function shortcut(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    if (!open.value && document.querySelector('[role="dialog"][data-state="open"]')) return
    event.preventDefault()
    open.value = !open.value
  }
}
function selectFirst(event: KeyboardEvent) {
  if (!results.value.length) return
  event.preventDefault()
  const first = document.querySelector<HTMLElement>('.global-search-results a')
  if (event.key === 'Enter') first?.click()
  else first?.focus()
}

onMounted(() => window.addEventListener('keydown', shortcut))
onUnmounted(() => { revision++; window.removeEventListener('keydown', shortcut) })
</script>

<template>
  <button
    ref="trigger"
    type="button"
    class="global-search-trigger"
    :aria-label="t('shell.search')"
    aria-haspopup="dialog"
    aria-keyshortcuts="Control+K Meta+K"
    @click="open = true"
  >
    <AppIcon name="search" />
    <span>{{ t('shell.search') }}</span>
    <kbd>Ctrl K</kbd>
  </button>
  <AppModal
    :open="open"
    :title="t('shell.search')"
    :description="t('shell.searchHelp')"
    @update:open="open = $event"
  >
    <label class="log-filter global-search-input">
      <AppIcon name="search" />
      <input
        v-model="query"
        class="app-control"
        type="search"
        :aria-label="t('shell.searchHelp')"
        :placeholder="t('shell.searchHelp')"
        @keydown.down="selectFirst"
        @keydown.enter="selectFirst"
      >
    </label>
    <p
      v-if="failed"
      class="caption"
      role="status"
    >
      {{ t('shell.searchFailed') }}
    </p>
    <p
      v-else-if="loading && !results.length"
      class="caption"
      role="status"
    >
      {{ t('git.loading') }}
    </p>
    <p
      v-else-if="!results.length"
      class="caption"
    >
      {{ t('shell.searchEmpty') }}
    </p>
    <ul class="global-search-results">
      <li
        v-for="(item,index) in results"
        :key="item.to"
      >
        <RouterLink
          :to="item.to"
          @keydown.up.prevent="move($event,index)"
          @keydown.down.prevent="move($event,index)"
          @click="open = false"
        >
          <AppIcon :name="item.icon" /><span>{{ item.label }}</span><AppIcon
            name="chevron"
            :size="13"
          />
        </RouterLink>
      </li>
    </ul>
  </AppModal>
</template>
