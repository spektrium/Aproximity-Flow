<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import AppIcon from './AppIcon.vue'
import type { Project } from '../api/identity'

const props = defineProps<{
  projectID: string
  current?: Project
  choices: Project[]
  loading: boolean
  failed: boolean
  compact: boolean
}>()
const emit = defineEmits<{ select: [id: string]; retry: []; expand: [] }>()
const { t } = useI18n()
const open = ref(false)
const query = ref('')
const search = ref<HTMLInputElement>()

const duplicates = computed(() => {
  const counts = new Map<string, number>()
  for (const item of props.choices) counts.set(item.name, (counts.get(item.name) ?? 0) + 1)
  return counts
})
const label = computed(() => {
  if (props.current?.id === props.projectID) return displayName(props.current)
  const listed = props.choices.find(item => item.id === props.projectID)
  if (listed) return displayName(listed)
  if (props.loading) return t('ux05.switcherLoading')
  if (props.failed) return t('ux05.switcherFailed')
  if (props.projectID) return t('ux05.switcherUnavailable')
  return t('ux05.noProjects')
})
const visible = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return props.choices.filter(item => {
    if (!needle) return true
    return [item.name, item.slug, item.organization_name].some(part => part.toLocaleLowerCase().includes(needle))
  })
})

function displayName(item: Project) {
  return (duplicates.value.get(item.name) ?? 0) > 1 || props.choices.some(other => other.organization_id !== item.organization_id)
    ? `${item.organization_name} / ${item.name}`
    : item.name
}

watch(open, async (value) => {
  if (!value) {
    query.value = ''
    return
  }
  await nextTick()
  search.value?.focus()
})

function choose(id: string) {
  open.value = false
  if (id !== props.projectID) emit('select', id)
}
</script>

<template>
  <div
    class="project-switcher"
    :data-compact="compact"
  >
    <button
      v-if="compact"
      type="button"
      class="project-switcher-compact"
      :title="label"
      :aria-label="t('shell.switchProject') + ': ' + label"
      @click="emit('expand')"
    >
      <AppIcon name="folder" />
    </button>
    <PopoverRoot
      v-else
      v-model:open="open"
    >
      <PopoverTrigger
        class="project-switcher-trigger"
        :aria-label="t('shell.switchProject')"
        :title="label"
      >
        <AppIcon name="folder" />
        <span class="project-switcher-name">{{ label }}</span>
        <AppIcon
          name="down"
          :size="13"
        />
      </PopoverTrigger>
      <PopoverPortal>
        <PopoverContent
          class="project-switcher-panel"
          side="right"
          align="start"
          :side-offset="8"
        >
          <label class="project-switcher-search">
            <AppIcon
              name="search"
              :size="14"
            />
            <input
              ref="search"
              v-model="query"
              class="app-control"
              type="search"
              :placeholder="t('ux05.switcherSearch')"
              :aria-label="t('ux05.switcherSearch')"
            >
          </label>
          <p
            v-if="loading"
            class="caption"
            role="status"
          >
            {{ t('ux05.switcherLoading') }}
          </p>
          <ul
            v-if="loading && current && current.id === projectID"
            class="project-switcher-list"
            role="listbox"
            :aria-label="t('shell.switchProject')"
          >
            <li>
              <button
                type="button"
                role="option"
                aria-selected="true"
                data-current="true"
              >
                <AppIcon name="folder" />
                <span><strong>{{ current.name }}</strong></span>
              </button>
            </li>
          </ul>
          <p
            v-else-if="failed"
            class="caption"
            role="alert"
          >
            {{ t('ux05.switcherFailed') }}
            <button
              type="button"
              class="text-button"
              @click="emit('retry')"
            >
              {{ t('status.refresh') }}
            </button>
          </p>
          <p
            v-else-if="!choices.length"
            class="caption"
          >
            {{ t('ux05.noProjects') }}
          </p>
          <ul
            v-else
            class="project-switcher-list"
            role="listbox"
            :aria-label="t('shell.switchProject')"
          >
            <li
              v-for="item in visible"
              :key="item.id"
            >
              <button
                type="button"
                role="option"
                :aria-selected="item.id === projectID"
                :data-current="item.id === projectID"
                @click="choose(item.id)"
              >
                <AppIcon name="folder" />
                <span>
                  <strong>{{ item.name }}</strong>
                  <small v-if="(duplicates.get(item.name) ?? 0) > 1 || choices.some(other => other.organization_id !== item.organization_id)">{{ item.organization_name }} · {{ item.slug }}</small>
                </span>
              </button>
            </li>
          </ul>
          <p
            v-if="!loading && choices.length && !visible.length"
            class="caption"
          >
            {{ t('ux05.switcherEmpty') }}
          </p>
          <RouterLink
            class="project-switcher-all"
            to="/projects"
            @click="open = false"
          >
            {{ t('ux05.allProjects') }}
          </RouterLink>
        </PopoverContent>
      </PopoverPortal>
    </PopoverRoot>
  </div>
</template>
