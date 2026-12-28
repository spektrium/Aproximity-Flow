<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import AppModal from './AppModal.vue'
import { searchWorkspace } from '../api/history'
import { listProjects, type Project } from '../api/identity'
const props = defineProps<{ pages: { to: string; label: string; icon: string }[] }>()
const { t } = useI18n()
const route = useRoute()
const open = ref(false)
const query = ref('')
const projects = ref<Project[]>([])
const remote = ref<{ to: string; label: string; icon: string }[]>([])
const failed = ref(false)
const catalogLoading = ref(false)
const remoteLoading = ref(false)
const loading = computed(() => catalogLoading.value || remoteLoading.value)
const trigger = ref<HTMLButtonElement>()
let revision = 0
let catalogRevision = 0
let timer: ReturnType<typeof setTimeout> | undefined
let abort: AbortController | undefined

const results = computed(() => {
  const keyword = query.value.trim().toLocaleLowerCase()
  const granted = (permission: string) => projects.value.some(project => project.permissions?.includes(permission) === true)
  const pages = props.pages.filter(page => {
    if (page.to === '/artifacts') return granted('artifact.read')
    if (page.to === '/configuration') return granted('pipeline.read')
    if (page.to.startsWith('/modules')) return granted('pipeline.read')
    return true
  }).filter(page => !keyword || page.label.toLocaleLowerCase().includes(keyword))
  const projectHits = projects.value
    .filter(project => !keyword || [project.name, project.slug, project.organization_name].some(part => part.toLocaleLowerCase().includes(keyword)))
    .map(project => ({
      to: `/projects/${project.id}`,
      label: projects.value.some(other => other.id !== project.id && other.name === project.name)
        ? `${project.organization_name} / ${project.name}`
        : project.name,
      icon: 'folder',
    }))
  const seen = new Set<string>()
  return [...pages, ...projectHits, ...remote.value].filter(item => {
    if (seen.has(item.to + item.label)) return false
    seen.add(item.to + item.label)
    return true
  }).slice(0, 12)
})

async function loadCatalog() {
  const current = ++catalogRevision
  catalogLoading.value = true
  failed.value = false
  try {
    const response = await listProjects()
    if (current !== catalogRevision) return
    if (response.status !== 200 || !Array.isArray(response.body?.items)) {
      failed.value = true
      return
    }
    projects.value = response.body.items
  } catch {
    if (current === catalogRevision) failed.value = true
  } finally {
    if (current === catalogRevision) catalogLoading.value = false
  }
}

async function searchRemote(keyword: string, current: number) {
  abort?.abort()
  abort = new AbortController()
  remote.value = []
  if (keyword.length < 2 && !/^#?\d+$/.test(keyword)) {
    if (current === revision) remoteLoading.value = false
    return
  }
  remoteLoading.value = true
  const signal = abort.signal
  try {
    const listed = await searchWorkspace(keyword, signal)
    if (current !== revision) return
    if (listed.status !== 200) {
      failed.value = true
      return
    }
    remote.value = (listed.body.items ?? []).slice(0, 8).map(item => ({
      to: item.kind === 'definition'
        ? `/configuration?project=${encodeURIComponent(item.project_id)}&definition=${encodeURIComponent(item.id)}`
        : `/pipelines/${item.id}?project=${encodeURIComponent(item.project_id)}`,
      label: item.label,
      icon: item.kind === 'definition' ? 'layers' : 'pipeline',
    }))
  } catch {
    if (current === revision && !signal.aborted) failed.value = true
  } finally {
    if (current === revision) remoteLoading.value = false
  }
}

watch(open, async (show, wasOpen) => {
  revision++
  catalogRevision++
  if (!show) {
    abort?.abort()
    clearTimeout(timer)
    if (wasOpen) {
      await nextTick()
      trigger.value?.focus()
    }
    return
  }
  query.value = ''
  remote.value = []
  projects.value = []
  failed.value = false
  remoteLoading.value = false
  await loadCatalog()
})
watch(query, (value) => {
  if (!open.value) return
  revision++
  const current = revision
  abort?.abort()
  clearTimeout(timer)
  remote.value = []
  remoteLoading.value = Boolean(value.trim())
  timer = setTimeout(() => { void searchRemote(value.trim(), current) }, 180)
})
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
  if (loading.value || !results.value.length) return
  event.preventDefault()
  const first = document.querySelector<HTMLElement>('.global-search-results a')
  if (event.key === 'Enter') first?.click()
  else first?.focus()
}

onMounted(() => window.addEventListener('keydown', shortcut))
onUnmounted(() => { revision++; catalogRevision++; abort?.abort(); clearTimeout(timer); window.removeEventListener('keydown', shortcut) })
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
      {{ t('ux05.loadingRuns') }}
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
        :key="item.to + item.label"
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
