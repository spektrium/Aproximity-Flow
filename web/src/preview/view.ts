import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { delay } from './actions'
import { exampleView } from './catalog'

export function useExampleView() {
  const route = useRoute()
  const router = useRouter()
  const pending = ref(false)
  const view = computed(() => exampleView(route.query.view))

  async function clearView() {
    if (pending.value) return
    pending.value = true
    await delay(200)
    const query = { ...route.query }
    delete query.view
    await router.replace({ query })
    pending.value = false
  }

  return { view, pending, clearView }
}
