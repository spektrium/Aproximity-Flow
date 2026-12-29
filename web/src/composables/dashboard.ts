import { onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { APIClientError } from '../api/client'
import { listProjects, type Project } from '../api/identity'
import { listAccessibleHistory, listAttention, validActivity, type AttentionItem, type DailyRuns, type HistoryRun } from '../api/history'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'

export type Section = 'projects' | 'recent' | 'activity' | 'attention' | 'active'
type Request = Exclude<Section, 'active'>
const day = 86_400_000
export function useDashboard(days: { value: number }) {
  const workspace = useWorkspaceStore()
  const session = useSessionStore()
  const projects = ref<Project[]>([])
  const recent = ref<HistoryRun[]>([])
  const totals = ref<DailyRuns[]>([])
  const periodEnd = ref(new Date())
  const attention = ref<AttentionItem[]>([])
  const attentionTotal = ref<number>()
  const activeTotal = ref<number>()
  const state = reactive<Record<Section, string>>({ projects: '', recent: '', activity: '', attention: '', active: '' })
  const jobs = new Map<Request, AbortController>()
  let refreshed = 0

  function clear(section: Section) {
    state[section] = 'loading'
    if (section === 'projects') projects.value = []
    if (section === 'recent') recent.value = []
    if (section === 'activity') totals.value = []
    if (section === 'active') activeTotal.value = undefined
    if (section === 'attention') {
      attention.value = []
      attentionTotal.value = undefined
    }
  }

  async function load(section: Section, periodOnly = false) {
    const key = section === 'active' ? 'activity' : section
    jobs.get(key)?.abort()
    const controller = new AbortController()
    jobs.set(key, controller)
    const { signal } = controller
    // days returns two independent metrics. Preserve an already known active
    // count during a range change, and validate each field separately.
    const updateActive = key === 'activity' && (!periodOnly || state.active === 'loading')
    const updateActivity = key === 'activity' && section !== 'active'
    if (updateActive) clear('active')
    if (key !== 'activity' || updateActivity) clear(key)
    const timer = setTimeout(() => controller.abort('timeout'), 15000)
    function check(status: number) {
      if (status !== 200) throw new APIClientError(status, 'http', '')
    }
    try {
      if (key === 'projects') {
        const { status, body } = await listProjects(signal)
        if (signal.aborted) return
        check(status)
        if (!Array.isArray(body?.items) || !body.items.every(item => item &&
          [item.id, item.name, item.organization_id, item.organization_name].every(value => typeof value === 'string' && value.length)
          && Array.isArray(item.permissions) && item.permissions.every((value: unknown) => typeof value === 'string')
        )) throw new Error('invalid_response')
        projects.value = body.items
      } else if (key === 'attention') {
        const { status, body } = await listAttention(1, '', false, '', signal)
        if (signal.aborted) return
        check(status)
        attention.value = body.items.slice(0, 5)
        attentionTotal.value = body.total
      } else {
        const range = days.value
        const params = new URLSearchParams()
        if (key === 'activity') params.set('days', String(range))
        const { status, body } = await listAccessibleHistory([], params, signal)
        if (signal.aborted) return
        check(status)
        if (key === 'recent') recent.value = body.items.slice(0, 8)
        if (updateActive) {
          if (typeof body.active === 'number' && Number.isSafeInteger(body.active) && body.active >= 0) {
            activeTotal.value = body.active
            state.active = ''
          } else state.active = 'invalid'
        }
        if (updateActivity) {
          const start = body.range_start === undefined ? Math.floor(Date.now() / day) * day - (range - 1) * day : Date.parse(body.range_start)
          const rows = body.activity === undefined && !body.items.length ? [] : body.activity
          if (!Number.isFinite(start) || start % day || !rows || !validActivity(rows, start, range) || (!rows.length && body.items.length)) throw new Error('invalid_response')
          periodEnd.value = new Date(start + (range - 1) * day)
          totals.value = rows
        }
      }
      if (key !== 'activity' || updateActivity) state[key] = ''
    } catch (error) {
      if (jobs.get(key) !== controller) return
      const failure = signal.reason === 'timeout' ? 'timeout' : error instanceof APIClientError && error.code !== 'invalid_response'
        ? String(error.status || 'network') : 'invalid'
      if (key !== 'activity' || updateActivity) state[key] = failure
      if (updateActive && state.active === 'loading') state.active = failure
    } finally {
      clearTimeout(timer)
      if (jobs.get(key) === controller) jobs.delete(key)
    }
  }

  function reset() {
    for (const controller of jobs.values()) controller.abort()
    jobs.clear()
    for (const key of Object.keys(state) as Section[]) clear(key)
  }
  function enabled() { return workspace.ready && !workspace.failed && !!session.user }
  function refresh() {
    reset()
    if (!enabled()) return
    refreshed = Date.now()
    for (const key of ['projects', 'recent', 'activity', 'attention'] as const) void load(key)
  }
  function visible() {
    if (document.visibilityState === 'visible' && Date.now() - refreshed >= 30000) refresh()
  }
  watch([() => session.user?.id, () => workspace.ready, () => workspace.failed, () => workspace.projectsRevision,
    () => workspace.organizations.map(item => item.id).join()], refresh, { immediate: true })
  watch(() => days.value, () => { if (enabled()) void load('activity', true) })
  onMounted(() => document.addEventListener('visibilitychange', visible))
  onUnmounted(() => { reset(); document.removeEventListener('visibilitychange', visible) })
  return { projects, recent, totals, periodEnd, attention, attentionTotal, activeTotal, state, refresh, load }
}
