import { defineStore } from 'pinia'
import { ref } from 'vue'
import { APIClientError, getJSON } from '../api/client'
import { isUser, logout as logoutRequest, type User } from '../api/identity'

export const useSessionStore = defineStore('session', () => {
  const user = ref<User | null>(null)
  const csrf = ref('')
  const bootstrapRequired = ref(false)
  const bootstrapConfigured = ref(false)
  const ready = ref(false)
  const failure = ref('')

  async function load() {
    failure.value = ''
    try {
      const csrfRes = await getJSON<unknown>('/api/v1/auth/csrf')
      csrf.value = recordToken(csrfRes.body)
      const boot = await getJSON<unknown>('/api/v1/auth/bootstrap')
      bootstrapRequired.value = recordFlag(boot.body, 'required')
      bootstrapConfigured.value = recordFlag(boot.body, 'configured')
      const me = await getJSON<unknown>('/api/v1/auth/me')
      user.value = me.status === 200 && isRecord(me.body) && isUser(me.body.user) ? me.body.user : null
    } catch (error) {
      failure.value = error instanceof APIClientError ? error.code : 'network'
      user.value = null
    } finally {
      ready.value = true
    }
  }

  function adopt(next: User) {
    user.value = next
    bootstrapRequired.value = false
  }

  async function logout() {
    const result = await logoutRequest(csrf.value)
    if (result.status === 204 || result.status === 401) {
      user.value = null
    }
    return result
  }

  return { user, csrf, bootstrapRequired, bootstrapConfigured, ready, failure, load, adopt, logout }
})

function recordToken(body: unknown) {
  return isRecord(body) && typeof body.token === 'string' ? body.token : ''
}

function recordFlag(body: unknown, key: string) {
  return isRecord(body) && body[key] === true
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
