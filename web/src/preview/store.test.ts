import { createPinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import { usePreviewStore } from './store'

describe('preview store', () => {
  it('ignores a second cancel while the first is pending', async () => {
    vi.useFakeTimers()
    const store = usePreviewStore(createPinia())
    const first = store.cancel()
    const second = store.cancel()
    await vi.advanceTimersByTimeAsync(300)
    await expect(first).resolves.toBe('ok')
    await expect(second).resolves.toBe('busy')
    expect(store.run.status).toBe('canceled')
    expect(store.run.revision).toBe(8)
    vi.useRealTimers()
  })
})
