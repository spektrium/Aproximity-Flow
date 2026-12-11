import { defineStore } from 'pinia'
import { computed, onScopeDispose, ref } from 'vue'

type ToastTone = 'success' | 'error' | 'warning' | 'info'

export interface ToastItem {
  id: number
  tone: ToastTone
  text: string
  duration: number
}

const durations: Record<ToastTone, number> = { success: 5000, error: 9000, warning: 7000, info: 5000 }
const visibleCount = 3

export const useToasts = defineStore('toasts', () => {
  const queue = ref<ToastItem[]>([])
  const items = computed(() => queue.value.slice(0, visibleCount))
  const timers = new Map<number, ReturnType<typeof setTimeout>>()
  let sequence = 0

  function pause(id: number) {
    clearTimeout(timers.get(id))
    timers.delete(id)
  }

  function resume(id: number) {
    const item = items.value.find(candidate => candidate.id === id)
    if (!item?.duration || timers.has(id)) return
    timers.set(id, setTimeout(() => dismiss(id), item.duration))
  }

  function dismiss(id: number) {
    const next = queue.value[visibleCount]
    pause(id)
    queue.value = queue.value.filter(item => item.id !== id)
    if (next) resume(next.id)
  }

  function push(tone: ToastTone, text: string, options?: { persistent?: boolean }) {
    if (!text || queue.value.some(item => item.tone === tone && item.text === text)) return
    const id = ++sequence
    queue.value.push({ id, tone, text, duration: options?.persistent ? 0 : durations[tone] })
    resume(id)
  }

  onScopeDispose(() => { for (const id of timers.keys()) pause(id) })
  return { items, push, dismiss, pause, resume }
})
