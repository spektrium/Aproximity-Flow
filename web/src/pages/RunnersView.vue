<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppIcon from '../components/AppIcon.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import StatusBadge from '../components/StatusBadge.vue'
import NewRunnerView from './NewRunnerView.vue'
import RunnerDetailView from './RunnerDetailView.vue'
import { apiCode, canManage } from '../api/identity'
import { listRunners, runnerAction, type RunnerRecord } from '../api/runners'
import { useIdentityText } from '../composables/identityText'
import { formatStamp } from '../composables/runTime'
import { useSessionStore } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useWorkspaceStore } from '../stores/workspace'

type RunnerAction = 'pause' | 'resume' | 'drain' | 'revoke'

const { t, locale } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const toasts = useToasts()
const route = useRoute()
const workspace = useWorkspaceStore()
const { selected, organization, ready } = storeToRefs(workspace)
const runners = ref<RunnerRecord[]>([])
const loading = ref(false)
const loaded = ref(false)
const pending = ref(false)
const loadError = ref('')
const error = ref('')
const confirm = ref<{ runner: RunnerRecord; action: 'drain' | 'revoke' }>()
const search = ref('')
const status = ref('')
const tag = ref('')
let revision = 0
let interval: number

const wizardOpen = computed(() => route.name === 'runner-new')
const detailID = computed(() => route.name === 'runner-detail' && typeof route.params.id === 'string' ? route.params.id : '')
const manageable = computed(() => canManage(organization.value?.role ?? ''))
const tags = computed(() => [...new Set(runners.value.flatMap(runner => runner.tags))].sort())
const online = computed(() => runners.value.filter(runner => (runner.connectivity ?? runner.status) === 'online' && runner.status !== 'revoked'))
const stats = computed(() => [
  { icon: 'health', label: t('redesign.online'), value: online.value.length, tone: 'success' },
  { icon: 'slash', label: t('redesign.offline'), value: runners.value.filter(runner => (runner.connectivity ?? runner.status) === 'offline' && runner.status !== 'revoked').length, tone: 'neutral' },
  { icon: 'clock', label: t('runners.busy'), value: runners.value.filter(runner => (runner.active_attempts ?? 0) > 0).length, tone: 'warning' },
  { icon: 'runners', label: t('runners.draining'), value: runners.value.filter(runner => runner.draining).length, tone: 'accent' },
  { icon: 'dashboard', label: t('dashboard.slots'), value: runners.value.reduce((sum, runner) => sum + (runner.available_slots ?? (runner.status === 'online' && !runner.draining ? runner.concurrency : 0)), 0), tone: 'accent' },
])
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  return runners.value.filter(runner =>
    (!status.value || runner.status === status.value || runner.connectivity === status.value || runner.administrative_state === status.value || (status.value === 'busy' && (runner.active_attempts ?? 0) > 0)) &&
    (!tag.value || runner.tags.includes(tag.value)) &&
    (!query || [runner.name, runner.executor, ...runner.tags].some(value => value.toLowerCase().includes(query))),
  )
})

watch(selected, () => {
  runners.value = []
  loaded.value = false
  status.value = ''
  tag.value = ''
  confirm.value = undefined
  error.value = ''
  void refresh()
}, { immediate: true })
watch(wizardOpen, async open => {
  if (open) return
  void refresh()
  await nextTick()
  document.getElementById('new-runner-link')?.focus()
})
watch(detailID, (id, previous) => { if (!id && previous) void refresh() })
onMounted(() => {
  interval = window.setInterval(() => { if (!wizardOpen.value && !pending.value && !loading.value) void refresh() }, 10000)
})
onUnmounted(() => { revision++; window.clearInterval(interval) })

async function refresh() {
  const current = ++revision
  const id = selected.value
  loadError.value = ''
  loading.value = Boolean(id)
  if (!id) return
  try {
    const result = await listRunners(id)
    if (current !== revision) return
    if (result.status !== 200 || !Array.isArray(result.body?.items)) {
      loadError.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    runners.value = result.body.items
    loaded.value = true
    if (tag.value && !tags.value.includes(tag.value)) tag.value = ''
  } catch {
    if (current === revision) loadError.value = errorText('network')
  } finally {
    if (current === revision) loading.value = false
  }
}

async function act(runner: RunnerRecord, action: RunnerAction) {
  if (pending.value || !manageable.value || runner.organization_id !== selected.value) return
  const id = selected.value
  pending.value = true
  confirm.value = undefined
  error.value = ''
  try {
    const result = await runnerAction(session.csrf, runner.id, action)
    if (id !== selected.value) return
    if (result.status === 204) toasts.push('success', t('redesign.actionDone'))
    else error.value = errorText(apiCode(result.body) || 'unknown')
    await refresh()
  } catch {
    if (id === selected.value) error.value = errorText('network')
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="runner-page"
      :aria-busy="loading || pending"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('runners.title') }}</h1><p class="summary">
            {{ t('runners.summary') }}
          </p>
        </div>
        <div class="dashboard-actions">
          <AppButton
            variant="secondary"
            :disabled="!selected"
            :pending="loading"
            @click="refresh"
          >
            <AppIcon name="refresh" />{{ t('status.refresh') }}
          </AppButton>
          <RouterLink
            v-if="manageable"
            id="new-runner-link"
            class="btn"
            data-variant="primary"
            :to="{ name: 'runner-new' }"
          ><AppIcon name="plus" />{{ t('runners.new') }}</RouterLink>
        </div>
      </header>
      <p
        v-if="error || loadError"
        class="alert"
        role="alert"
      >
        {{ error || loadError }}
      </p>
      <div
        v-if="workspace.failed"
        class="alert"
        role="alert"
      >
        {{ t('dashboard.workspaceError') }}
        <AppButton
          variant="secondary"
          @click="workspace.load()"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </div>
      <SkeletonBlock v-else-if="!ready || (loading && !loaded)" />
      <p
        v-else-if="!selected"
        class="card dashboard-empty"
      >
        {{ t('ux05.chooseOrgToContinue') }}
      </p>
      <template v-else-if="loaded">
        <div class="dashboard-kpis">
          <article
            v-for="metric in stats"
            :key="metric.label"
            class="card dashboard-metric"
          >
            <span
              class="metric-icon"
              :data-tone="metric.tone"
            ><AppIcon
              :name="metric.icon"
              :size="18"
            /></span>
            <div><h2>{{ metric.label }}</h2><strong>{{ metric.value }}</strong></div>
          </article>
        </div>
        <h2 class="runner-section-title">
          {{ t('runners.title') }} <span class="tab-count">{{ runners.length }}</span>
        </h2>
        <div class="list-filters">
          <label class="log-filter">
            <AppIcon name="search" />
            <input
              v-model="search"
              class="app-control"
              type="search"
              :aria-label="t('redesign.searchRunners')"
              :placeholder="t('redesign.searchRunners')"
            >
          </label>
          <select
            v-model="status"
            class="app-control"
            :aria-label="t('engine.status')"
          >
            <option value="">
              {{ t('redesign.allStatuses') }}
            </option>
            <option
              v-for="key in ['online', 'offline', 'never_connected', 'degraded', 'paused', 'draining', 'busy', 'revoked']"
              :key="key"
              :value="key"
            >
              {{ t(`runners.state.${key}`) }}
            </option>
          </select>
          <select
            v-model="tag"
            class="app-control"
            :aria-label="t('runners.tags')"
          >
            <option value="">
              {{ t('redesign.allTags') }}
            </option>
            <option
              v-for="key in tags"
              :key="key"
              :value="key"
            >
              {{ key }}
            </option>
          </select>
        </div>
        <div class="pipeline-panel table-wrap">
          <table
            v-if="filtered.length"
            class="runner-table"
          >
            <thead>
              <tr>
                <th scope="col">
                  {{ t('runners.name') }}
                </th><th scope="col">
                  {{ t('engine.status') }}
                </th>
                <th scope="col">
                  {{ t('redesign.executor') }}
                </th><th scope="col">
                  {{ t('runners.tags') }}
                </th>
                <th scope="col">
                  {{ t('runners.jobsSlots') }}
                </th><th scope="col">
                  {{ t('status.version') }}
                </th>
                <th scope="col">
                  {{ t('redesign.lastSeen') }}
                </th><th
                  v-if="manageable"
                  scope="col"
                >
                  <span class="sr-only">{{ t('redesign.actions') }}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="runner in filtered"
                :key="runner.id"
              >
                <td>
                  <RouterLink
                    class="link-button"
                    :to="{ name: 'runner-detail', params: { id: runner.id } }"
                  >{{ runner.name }}</RouterLink><small
                    v-if="runner.protected"
                    class="caption runner-protected"
                  >{{ t('runners.protected') }}</small>
                </td>
                <td>
                  <StatusBadge
                    v-if="runner.status === 'revoked' || !runner.connectivity || ['online', 'offline'].includes(runner.connectivity)"
                    :status="runner.status === 'revoked' ? 'revoked' : runner.connectivity ?? runner.status"
                  />
                  <span
                    v-else
                    class="badge"
                  >{{ t(`runners.state.${runner.connectivity}`) }}</span><small
                    v-if="runner.draining || runner.status === 'paused'"
                    class="caption runner-protected"
                  >{{ t(runner.draining ? 'runners.draining' : 'runners.state.paused') }}</small>
                </td>
                <td>{{ runner.executor === 'docker' ? 'Docker' : runner.executor }}</td>
                <td>
                  <span
                    v-for="item in runner.tags"
                    :key="item"
                    class="runner-tag"
                  >{{ item }}</span><span
                    v-if="!runner.tags.length"
                    class="caption"
                  >—</span>
                </td>
                <td>{{ runner.active_attempts === undefined ? runner.concurrency : `${runner.active_attempts} / ${runner.available_slots ?? 0}` }}</td><td>{{ runner.version || '—' }}</td><td>{{ formatStamp(runner.last_heartbeat, locale) }}</td>
                <td v-if="manageable">
                  <div
                    v-if="runner.status !== 'revoked'"
                    class="row-actions"
                  >
                    <AppButton
                      v-if="runner.status === 'online' && !runner.draining"
                      variant="secondary"
                      :disabled="pending"
                      @click="act(runner, 'pause')"
                    >
                      {{ t('runners.pause') }}
                    </AppButton>
                    <AppButton
                      v-else-if="runner.status === 'paused' || runner.draining"
                      variant="secondary"
                      :disabled="pending"
                      @click="act(runner, 'resume')"
                    >
                      {{ t('runners.resume') }}
                    </AppButton>
                    <AppButton
                      v-if="runner.status === 'online' && !runner.draining"
                      variant="secondary"
                      :disabled="pending"
                      @click="confirm = { runner, action: 'drain' }"
                    >
                      {{ t('runners.drain') }}
                    </AppButton>
                    <AppButton
                      variant="ghost"
                      :disabled="pending"
                      @click="confirm = { runner, action: 'revoke' }"
                    >
                      {{ t('runners.revoke') }}
                    </AppButton>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
          <p
            v-else
            class="dashboard-empty"
          >
            {{ t(runners.length ? 'redesign.noFiltered' : 'runners.empty') }}
          </p>
        </div>
      </template>
      <NewRunnerView v-if="wizardOpen" />
      <RunnerDetailView
        v-if="detailID"
        :id="detailID"
      />
      <AppModal
        :open="Boolean(confirm)"
        :title="confirm ? `${t(`runners.${confirm.action}Title`)} · ${confirm.runner.name}` : ''"
        :description="confirm ? t(`runners.${confirm.action}Body`) : undefined"
        @update:open="!$event && (confirm = undefined)"
      >
        <div
          v-if="confirm"
          class="modal-actions"
        >
          <AppButton
            variant="secondary"
            @click="confirm = undefined"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            variant="danger"
            :disabled="pending"
            @click="act(confirm.runner, confirm.action)"
          >
            {{ t(`runners.${confirm.action}`) }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>
