import { defineStore } from 'pinia'
import { ref } from 'vue'

export interface ToastItem {
  id: number
  tone: 'success' | 'error'
  text: string
}

export const useToasts = defineStore('toasts', () => {
  const items = ref<ToastItem[]>([])
  let sequence = 0

  function dismiss(id: number) {
    items.value = items.value.filter((item) => item.id !== id)
  }

  function push(tone: ToastItem['tone'], text: string) {
    const id = ++sequence
    items.value = [...items.value, { id, tone, text }]
    setTimeout(() => dismiss(id), 4000)
  }

  return { items, push, dismiss }
})
