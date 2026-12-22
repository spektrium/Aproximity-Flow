<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import { getJSON, sendJSON } from '../api/client'
import { getProject, type Project } from '../api/identity'
import { useSessionStore } from '../stores/session'

interface Schedule {
  id: string
  cron: string
  timezone: string
  ref?: string
  active: boolean
  paused: boolean
  misfire: string
  next_occurrence?: string
  last_occurrence?: string
  last_skip_reason?: string
}

const { t, locale } = useI18n()
const route = useRoute()
const session = useSessionStore()
const project = ref<Project>()
const items = ref<Schedule[]>([])
const history = ref<{ id: string; number: number; status: string; trigger: string; created_at: string }[]>([])
const loading = ref(true)
const pending = ref('')
const failed = ref(false)
const actionError = ref('')
const missing = ref(false)
const projectID = computed(() => String(route.params.id || route.query.project || ''))
const canManage = computed(() => project.value?.permissions?.includes('schedule.manage') ?? false)
const canRun = computed(() => project.value?.permissions?.includes('pipeline.run') ?? false)

async function load() {
  failed.value = false
  missing.value = false
  if (!projectID.value) {
    loading.value = false
    return
  }
  loading.value = true
  try {
    const current = await getProject(projectID.value)
    if (current.status === 404) {
      missing.value = true
      return
    }
    if (current.status !== 200 || !current.body?.project) {
      failed.value = true
      return
    }
    project.value = current.body.project
    const res = await getJSON<{ items: Schedule[]; history?: typeof history.value }>(`/api/v1/projects/${projectID.value}/schedules`)
    if (res.status === 200 && Array.isArray(res.body?.items)) {
      items.value = res.body.items
      history.value = Array.isArray(res.body.history) ? res.body.history : []
    } else failed.value = true
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

async function act(id: string, action: 'pause' | 'resume' | 'run') {
  if (pending.value) return
  pending.value = id + action
  actionError.value = ''
  try {
    const res = await sendJSON(`/api/v1/schedules/${id}/${action}`, 'POST', {}, session.csrf)
    if (res.status !== 204 && res.status !== 201) actionError.value = t('schedules.actionError')
    else await load()
  } catch {
    actionError.value = t('schedules.actionError')
  } finally {
    pending.value = ''
  }
}

onMounted(load)
watch(projectID, load)
</script>

<template>
  <section :aria-busy="loading">
    <header class="page-head">
      <div>
        <h1>{{ t('schedules.title') }}</h1>
        <p class="summary">
          {{ t('schedules.summary') }}
        </p>
      </div>
    </header>
    <p
      v-if="!projectID"
      class="summary"
    >
      {{ t('schedules.pickProject') }}
    </p>
    <SkeletonBlock v-else-if="loading" />
    <p
      v-else-if="missing"
      class="alert"
      role="alert"
    >
      {{ t('identity.errors.not_found') }}
    </p>
    <p
      v-else-if="failed"
      class="alert"
      role="alert"
    >
      {{ t('schedules.error') }}
      <AppButton
        variant="secondary"
        @click="load"
      >
        {{ t('status.refresh') }}
      </AppButton>
    </p>
    <p
      v-if="actionError && !failed && !missing && projectID"
      class="alert"
      role="alert"
    >
      {{ actionError }}
    </p>
    <p
      v-if="!failed && !missing && projectID && !loading && items.length === 0"
      class="summary"
    >
      {{ t('schedules.empty') }}
    </p>
    <div
      v-if="!failed && !missing && projectID && !loading && items.length"
      class="card table-wrap"
    >
      <table class="recent-table">
        <thead>
          <tr>
            <th scope="col">
              {{ t('schedules.cron') }}
            </th>
            <th scope="col">
              {{ t('schedules.timezone') }}
            </th>
            <th scope="col">
              {{ t('schedules.ref') }}
            </th>
            <th scope="col">
              {{ t('schedules.next') }}
            </th>
            <th scope="col">
              {{ t('schedules.state') }}
            </th>
            <th scope="col">
              {{ t('schedules.skip') }}
            </th>
            <th scope="col">
              {{ t('schedules.actions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in items"
            :key="item.id"
          >
            <td class="mono">
              {{ item.cron }}
            </td>
            <td>{{ item.timezone }}</td>
            <td class="mono">
              {{ item.ref || '—' }}
            </td>
            <td>{{ item.next_occurrence ? new Date(item.next_occurrence).toLocaleString(locale) : '—' }}</td>
            <td>{{ !item.active ? t('schedules.inactive') : item.paused ? t('schedules.paused') : t('schedules.active') }}</td>
            <td>{{ item.last_skip_reason || item.misfire }}</td>
            <td>
              <AppButton
                v-if="canManage && item.active && !item.paused"
                variant="secondary"
                :pending="pending === item.id + 'pause'"
                @click="act(item.id, 'pause')"
              >
                {{ t('schedules.pause') }}
              </AppButton>
              <AppButton
                v-if="canManage && item.active && item.paused"
                variant="secondary"
                :pending="pending === item.id + 'resume'"
                @click="act(item.id, 'resume')"
              >
                {{ t('schedules.resume') }}
              </AppButton>
              <AppButton
                v-if="canRun && item.active && !item.paused"
                :pending="pending === item.id + 'run'"
                @click="act(item.id, 'run')"
              >
                {{ t('schedules.run') }}
              </AppButton>
              <span v-if="!canManage && !canRun">{{ t('schedules.readOnly') }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <section
      v-if="projectID && !loading && !missing && !failed"
      class="card"
    >
      <h2>{{ t('schedules.history') }}</h2>
      <p
        v-if="history.length === 0"
        class="summary"
      >
        {{ t('schedules.historyEmpty') }}
      </p>
      <ul v-else>
        <li
          v-for="run in history"
          :key="run.id"
        >
          <RouterLink :to="`/pipelines/${run.id}`">
            #{{ run.number }} · {{ t(`engine.state.${run.status}`, run.status) }} · {{ run.trigger }}
          </RouterLink>
          · {{ new Date(run.created_at).toLocaleString(locale) }}
        </li>
      </ul>
    </section>
  </section>
</template>
