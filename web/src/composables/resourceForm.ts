import { onMounted, onUnmounted, type Ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'

// The same dirty check protects Escape, project switches and browser navigation.
export function useResourceForm(open: Ref<boolean>, dirty: () => boolean, close: () => void) {
  function leave() {
    if (open.value) close()
    return !open.value
  }
  function unload(event: BeforeUnloadEvent) {
    if (!open.value || !dirty()) return
    event.preventDefault()
    event.returnValue = true
  }
  onBeforeRouteLeave(leave)
  onBeforeRouteUpdate(leave)
  onMounted(() => window.addEventListener('beforeunload', unload))
  onUnmounted(() => window.removeEventListener('beforeunload', unload))
}
