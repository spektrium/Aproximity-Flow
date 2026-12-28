import { nextTick, onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

// Native fullscreen is exclusive. Keep the same invariant during the async
// request and in browsers that only support the CSS fallback.
let owner: HTMLElement | undefined

export function useFullscreen(element: Ref<HTMLElement | undefined>) {
  const expanded = ref(false)
  const fallback = ref(false)
  let trigger: HTMLElement | null = null
  function sync() {
    const wasOpen = expanded.value
    expanded.value = fallback.value || document.fullscreenElement === element.value
    if (wasOpen && !expanded.value) {
      if (owner === element.value) owner = undefined
      void nextTick(() => trigger?.focus({ preventScroll: true }))
    }
  }
  async function toggle() {
    const target = element.value
    if (!target) return
    if (fallback.value) {
      fallback.value = false
    } else if (document.fullscreenElement === target) {
      await document.exitFullscreen()
    } else {
      if (owner || document.fullscreenElement) return
      owner = target
      trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
      try {
        await target.requestFullscreen()
      } catch {
        if (owner !== target || !target.isConnected) return
        fallback.value = true
      }
    }
    sync()
  }
  function escape(event: KeyboardEvent) {
    if (event.key === 'Escape' && expanded.value) void toggle()
  }
  onMounted(() => {
    document.addEventListener('fullscreenchange', sync)
    document.addEventListener('keydown', escape)
  })
  onBeforeUnmount(() => {
    if (owner === element.value) owner = undefined
    document.removeEventListener('fullscreenchange', sync)
    document.removeEventListener('keydown', escape)
  })
  return { expanded, fallback, toggle }
}
