import { onMounted, onUnmounted, ref, type Ref } from 'vue'

export function useFullscreen(element: Ref<HTMLElement | undefined>) {
  const expanded = ref(false)
  const fallback = ref(false)
  function sync() {
    expanded.value = fallback.value || document.fullscreenElement === element.value
  }
  async function toggle() {
    const target = element.value
    if (!target) return
    if (fallback.value) {
      fallback.value = false
    } else if (document.fullscreenElement === target) {
      await document.exitFullscreen()
    } else {
      try {
        await target.requestFullscreen()
      } catch {
        fallback.value = true
      }
    }
    sync()
  }
  function escape(event: KeyboardEvent) {
    if (event.key === 'Escape' && fallback.value) void toggle()
  }
  onMounted(() => {
    document.addEventListener('fullscreenchange', sync)
    document.addEventListener('keydown', escape)
  })
  onUnmounted(() => {
    document.removeEventListener('fullscreenchange', sync)
    document.removeEventListener('keydown', escape)
  })
  return { expanded, fallback, toggle }
}
