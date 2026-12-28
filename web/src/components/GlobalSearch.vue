<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import AppModal from './AppModal.vue'
import { listDefinitions } from '../api/definitions'
import { listAccessibleHistory } from '../api/history'
import { listProjects, type Project } from '../api/identity'
const props = defineProps<{ pages: { to: string; label: string; icon: string }[] }>()
const { t } = useI18n()
const route = useRoute()
const open = ref(false)
const query = ref('')
const projects = ref<Project[]>([])
const remote = ref<{ to: string; label: string; icon: string }[]>([])
const failed = ref(false)
const loading = ref(false)
const trigger = ref<HTMLButtonElement>()
let revision = 0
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

async function loadCatalog(current: number) {
  loading.value = true
  failed.value = false
  try {
    const response = await listProjects()
    if (current !== revision) return
    if (response.status !== 200 || !Array.isArray(response.body?.items)) {
      failed.value = true
      return
    }
    projects.value = response.body.items
  } catch {
    if (current === revision) failed.value = true
  } finally {
    if (current === revision) loading.value = false
  }
}

async function searchRemote(keyword: string, current: number) {
  abort?.abort()
  abort = new AbortController()
  remote.value = []
  if (keyword.length < 2 && !/^#?\d+$/.test(keyword)) return
  loading.value = true
  const signal = abort.signal
  try {
    const params = new URLSearchParams({ q: keyword, page: '1' })
    const history = await listAccessibleHistory([], params, signal)
    if (current !== revision) return
    const runs = history.status === 200 ? history.items.slice(0, 6).map(run => ({
      to: `/pipelines/${run.id}?project=${encodeURIComponent(run.project_id)}`,
      label: `#${run.number} ${run.name || run.project_name || ''}${run.sha ? ' · ' + run.sha.slice(0, 8) : ''}`.trim(),
      icon: 'pipeline',
    })) : []
    const readable = projects.value.filter(project => project.permissions?.includes('pipeline.read'))
    const definitions = (await Promise.all(readable.map(async project => {
      const listed = await listDefinitions(project.id, signal)
      if (signal.aborted || listed.status !== 200) return []
      return listed.body.items
        .filter(item => [item.name, item.path].some(part => part.toLocaleLowerCase().includes(keyword.toLocaleLowerCase())))
        .slice(0, 3)
        .map(item => ({
          to: `/configuration?project=${encodeURIComponent(project.id)}&definition=${encodeURIComponent(item.id)}`,
          label: `${project.name} · ${item.name}`,
          icon: 'layers',
        }))
    }))).flat()
    if (current !== revision) return
    remote.value = [...runs, ...definitions].slice(0, 8)
    if (history.status !== 200) failed.value = true
  } catch {
    if (current === revision && !signal.aborted) failed.value = true
  } finally {
    if (current === revision) loading.value = false
  }
}

watch(open, async (show, wasOpen) => {
  const current = ++revision
  if (!show) {
    abort?.abort()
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
  await loadCatalog(current)
})
watch(query, (value) => {
  clearTimeout(timer)
  const current = revision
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
  if (!results.value.length) return
  event.preventDefault()
  const first = document.querySelector<HTMLElement>('.global-search-results a')
  if (event.key === 'Enter') first?.click()
  else first?.focus()
}

onMounted(() => window.addEventListener('keydown', shortcut))
onUnmounted(() => { revision++; abort?.abort(); clearTimeout(timer); window.removeEventListener('keydown', shortcut) })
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
