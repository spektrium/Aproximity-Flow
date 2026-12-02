import { defineStore } from 'pinia'
import { ref } from 'vue'
import { cancelRun, delay, retryRun, runManual, type ActionCode, type Role, type Run } from './actions'
import { freshRun, schedules as seedSchedules, users as seedUsers, type FixtureSchedule, type FixtureUser } from './fixtures'

export type ActionName = 'retry' | 'cancel' | 'manual' | 'invite' | 'pause' | 'view'

export const usePreviewStore = defineStore('preview', () => {
  const role = ref<Role>('operator')
  const run = ref<Run>(freshRun())
  const serverRevision = ref(run.value.revision)
  const selectedJobId = ref('test')
  const pending = ref<ActionName | null>(null)
  const users = ref<FixtureUser[]>(seedUsers.map((user) => ({ ...user })))
  const schedules = ref<FixtureSchedule[]>(seedSchedules.map((item) => ({ ...item })))

  function setRole(next: Role) {
    role.value = next
  }

  function reload() {
    const next = freshRun()
    next.revision = serverRevision.value
    run.value = next
  }

  async function commit(name: ActionName, apply: () => { ok: true; run: Run } | { ok: false; code: ActionCode }) {
    if (pending.value) return 'busy' as const
    pending.value = name
    const result = apply()
    await delay(250)
    pending.value = null
    if (!result.ok) {
      if (result.code === 'conflict') reload()
      return result.code
    }
    run.value = result.run
    serverRevision.value = result.run.revision
    return 'ok' as const
  }

  function retry() {
    return commit('retry', () => retryRun(run.value, role.value, serverRevision.value))
  }

  function cancel() {
    return commit('cancel', () => cancelRun(run.value, role.value, serverRevision.value))
  }

  function manual() {
    return commit('manual', () => runManual(run.value, selectedJobId.value, role.value, serverRevision.value))
  }

  async function invite(name: string, email: string) {
    if (pending.value) return 'busy' as const
    if (role.value !== 'operator') return 'forbidden' as const
    pending.value = 'invite'
    await delay(250)
    users.value = [...users.value, { id: email, name, email, role: 'member', status: 'invited' }]
    pending.value = null
    return 'ok' as const
  }

  async function pauseSchedule(id: string) {
    if (pending.value) return 'busy' as const
    if (role.value !== 'operator') return 'forbidden' as const
    const row = schedules.value.find((item) => item.id === id)
    if (!row || row.state !== 'active') return 'invalid_state' as const
    pending.value = 'pause'
    await delay(250)
    row.state = 'paused'
    pending.value = null
    return 'ok' as const
  }

  return {
    role,
    run,
    serverRevision,
    selectedJobId,
    pending,
    users,
    schedules,
    setRole,
    retry,
    cancel,
    manual,
    invite,
    pauseSchedule,
  }
})
