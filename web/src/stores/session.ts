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
  const expired = ref(false)

  function expire() {
    expired.value = true
    user.value = null
  }

  async function load() {
    ready.value = false
    failure.value = ''
    try {
      const csrfRes = await getJSON<unknown>('/api/v1/auth/csrf')
      csrf.value = recordToken(csrfRes.body)
      if (!csrf.value || csrfRes.status !== 200) throw new APIClientError(csrfRes.status, 'service', '')
      const boot = await getJSON<unknown>('/api/v1/auth/bootstrap')
      if (boot.status !== 200) throw new APIClientError(boot.status, 'service', '')
      bootstrapRequired.value = recordFlag(boot.body, 'required')
      bootstrapConfigured.value = recordFlag(boot.body, 'configured')
      const me = await getJSON<unknown>('/api/v1/auth/me')
      user.value = me.status === 200 && isRecord(me.body) && isUser(me.body.user) ? me.body.user : null
      if (me.status === 401 && sessionStorage.getItem('aflow.signedIn')) {
        expired.value = true
        sessionStorage.removeItem('aflow.signedIn')
      }
      if (!user.value && me.status !== 401) throw new APIClientError(me.status, 'service', '')
    } catch (error) {
      const status = error instanceof APIClientError ? error.status : 0
      failure.value = !status ? 'network' : status === 429 ? 'rate_limited' : 'service'
      user.value = null
    } finally {
      ready.value = true
    }
  }

  function adopt(next: User) {
    expired.value = false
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

  function can(permission: string) {
    if (user.value?.capabilities) return user.value.capabilities.includes(permission)
    return permission === 'platform.admin.access' && user.value?.platform_role === 'admin'
  }

  return { can, expired, expire, user, csrf, bootstrapRequired, bootstrapConfigured, ready, failure, load, adopt, logout }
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
