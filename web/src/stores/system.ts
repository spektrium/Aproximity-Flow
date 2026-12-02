import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  APIClientError,
  getJSON,
  isFeatureList,
  isLiveness,
  isReadiness,
  type Feature,
  type Liveness,
  type Readiness,
} from '../api/client'

export const useSystemStore = defineStore('system', () => {
  const loading = ref(true)
  const pending = ref(false)
  const errorCode = ref<string | null>(null)
  const requestID = ref('')
  const liveness = ref<Liveness | null>(null)
  const readiness = ref<Readiness | null>(null)
  const features = ref<Feature[]>([])

  async function load() {
    if (pending.value) return
    pending.value = true
    try {
      const [live, ready, catalog] = await Promise.all([
        getJSON<unknown>('/healthz'),
        getJSON<unknown>('/readyz'),
        getJSON<unknown>('/api/v1/features'),
      ])
      requestID.value = catalog.requestID || ready.requestID || live.requestID
      if (live.status !== 200 && live.status !== 503) {
        throw new APIClientError(live.status, 'request_failed', live.requestID)
      }
      if (ready.status !== 200 && ready.status !== 503) {
        throw new APIClientError(ready.status, 'request_failed', ready.requestID)
      }
      if (catalog.status !== 200) {
        throw new APIClientError(catalog.status, 'request_failed', catalog.requestID)
      }
      if (!isLiveness(live.body) || !isReadiness(ready.body) || !isFeatureList(catalog.body)) {
        throw new APIClientError(catalog.status, 'invalid_response', requestID.value)
      }
      liveness.value = live.body
      readiness.value = ready.body
      features.value = catalog.body.items
      errorCode.value = null
    } catch (error) {
      errorCode.value = error instanceof APIClientError ? error.code : 'unknown'
      if (error instanceof APIClientError && error.requestID) {
        requestID.value = error.requestID
      }
    } finally {
      pending.value = false
      loading.value = false
    }
  }

  return { loading, pending, errorCode, requestID, liveness, readiness, features, load }
})
