import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { listOrganizations, type Organization } from '../api/identity'
import { useSessionStore } from './session'

export const useWorkspaceStore = defineStore('workspace', () => {
  const session = useSessionStore()
  const organizations = ref<Organization[]>([])
  const selected = ref('')
  const ready = ref(false)
  const failed = ref(false)
  const organization = computed(() => organizations.value.find(item => item.id === selected.value))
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
      const stored = localStorage.getItem(`aflow.workspace.${userID}`)
      selected.value = organizations.value.find(item => item.id === (selected.value || stored))?.id ?? organizations.value[0]?.id ?? ''
    } catch {
      if (current === revision) failed.value = true
    } finally {
      if (current === revision) ready.value = true
    }
  }

  function select(id: string) {
    if (!organizations.value.some(item => item.id === id) || !session.user) return
    selected.value = id
    localStorage.setItem(`aflow.workspace.${session.user.id}`, id)
  }

  watch(() => session.user?.id, () => {
    organizations.value = []
    selected.value = ''
    void load()
  }, { immediate: true })

  return { organizations, organization, selected, ready, failed, load, select }
})
