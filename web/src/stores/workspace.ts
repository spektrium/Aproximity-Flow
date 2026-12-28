import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { canManage, listOrganizations, type Organization } from '../api/identity'
import { migrateRunPrefs } from '../features/runWorkspace'
import { useSessionStore } from './session'

export const useWorkspaceStore = defineStore('workspace', () => {
  const session = useSessionStore()
  const organizations = ref<Organization[]>([])
  const selected = ref('')
  const ready = ref(false)
  const failed = ref(false)
  const organization = computed(() => organizations.value.find(item => item.id === selected.value))
  const single = computed(() => organizations.value.length === 1)
  const multiple = computed(() => organizations.value.length > 1)
  const manageable = computed(() => organizations.value.filter(item => canManage(item.role)))
  const projectsRevision = ref(0)
  let revision = 0

  async function load() {
    const current = ++revision
    const userID = session.user?.id
    ready.value = false
    failed.value = false
    if (!userID) {
      organizations.value = []
      selected.value = ''
      ready.value = true
      return
    }
    try {
      const result = await listOrganizations()
      if (current !== revision) return
      if (result.status !== 200 || !Array.isArray(result.body?.items)) {
        failed.value = true
        return
      }
      organizations.value = result.body.items
      let stored: string | null = null
      try { stored = localStorage.getItem(`aflow.workspace.${userID}`) } catch { /* Session only. */ }
      const preferred = selected.value || stored || ''
      if (organizations.value.length === 1) selected.value = organizations.value[0].id
      else selected.value = organizations.value.find(item => item.id === preferred)?.id ?? ''
    } catch {
      if (current === revision) failed.value = true
    } finally {
      if (current === revision) ready.value = true
    }
  }

  function select(id: string) {
    if (!organizations.value.some(item => item.id === id) || !session.user) return
    selected.value = id
    migrateRunPrefs(session.user.id)
    try { localStorage.setItem(`aflow.workspace.${session.user.id}`, id) } catch { /* Session only. */ }
  }

  function unambiguousManageable() {
    return manageable.value.length === 1 ? manageable.value[0] : undefined
  }

  function bumpProjects() {
    projectsRevision.value += 1
  }

  watch(() => session.user?.id, () => {
    organizations.value = []
    selected.value = ''
    void load()
  }, { immediate: true })

  return { organizations, organization, selected, ready, failed, single, multiple, manageable, projectsRevision, load, select, unambiguousManageable, bumpProjects }
})
