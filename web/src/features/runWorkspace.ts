import { computed, onUnmounted, provide, ref, watch, type InjectionKey, type Ref } from 'vue'
import type { JobRun } from '../api/engine'

export function pickJob(jobs: JobRun[], requested: unknown, previous?: string) {
  return jobs.find(job => job.id === requested) ?? jobs.find(job => job.id === previous)
    ?? jobs.find(job => job.status === 'awaiting_approval')
    ?? jobs.find(job => job.status === 'failed' || job.status === 'unknown')
    ?? jobs.find(job => job.status === 'running')
    ?? jobs.find(job => job.status === 'manual' && !job.play_blocked)
    ?? jobs[0]
}

export function defaults() {
  return {
    version: 2, terminal: 'app' as 'app' | 'light' | 'dark', side: false, closed: false, right: 35, bottom: 0, jobs: 34,
    numbered: true, timestamps: false, wrapped: false, follow: true, stages: false,
  }
}
export const workspacePrefs: InjectionKey<Ref<ReturnType<typeof defaults>>> = Symbol('workspace')
const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n))
export function readPrefs(key: string) {
  const result = defaults()
  try {
    const raw = localStorage.getItem(key)
    if (raw === null) {
      const storedWidth = localStorage.getItem('aflow.pipeline.inspectorSize')
      if (storedWidth === null) return result
      const legacy = Number(storedWidth)
      if (legacy >= 26 && legacy <= 56) result.right = legacy
      return result
    }
    const saved = JSON.parse(raw)
    if (saved?.version !== 1 && saved?.version !== 2) return result
    if (saved.version === 2 && ['app', 'light', 'dark'].includes(saved.terminal)) result.terminal = saved.terminal
    for (const name of ['side', 'closed', 'numbered', 'timestamps', 'wrapped', 'follow', 'stages'] as const) {
      if (typeof saved[name] === 'boolean') result[name] = saved[name]
    }
    if (Number.isFinite(saved.right)) result.right = clamp(saved.right, 26, 56)
    if (Number.isFinite(saved.jobs)) result.jobs = clamp(saved.jobs, 23, 48)
    if (Number.isFinite(saved.bottom) && saved.bottom > 0) result.bottom = clamp(saved.bottom, 15, 75)
  } catch { /* Storage may be disabled. */ }
  return result
}

const runKey = (id: string) => 'aflow.runWorkspace.' + id

// Earlier builds shared the organization selector's key. Preserve only known
// preference fields before the selector can replace the old JSON with an ID.
export function migrateRunPrefs(id: string) {
  try {
    if (localStorage.getItem(runKey(id)) !== null) return
    const legacy = 'aflow.workspace.' + id
    const raw = localStorage.getItem(legacy)
    if (!raw?.trimStart().startsWith('{')) return
    const version = JSON.parse(raw)?.version
    if (version !== 1 && version !== 2) return
    const prefs = readPrefs(legacy)
    localStorage.setItem(runKey(id), JSON.stringify(prefs))
    return prefs
  } catch { /* Invalid or unavailable storage must not block navigation. */ }
}

export function useWorkspace(user: Ref<string | undefined>, tab: Ref<string>) {
  const root = ref<HTMLElement>()
  const prefs = ref(defaults())
  provide(workspacePrefs, prefs)
  const width = ref(0)
  const height = ref(0)
  const graphHeight = ref(150)
  const narrow = computed(() => width.value < 900)
  const layout = computed(() => {
    if (tab.value !== 'overview') return tab.value
    if (prefs.value.closed) return 'closed'
    return prefs.value.side && !narrow.value ? 'side' : 'bottom'
  })
  const horizontal = computed(() => layout.value === 'bottom')
  const split = computed(() => {
    const { jobs, right, bottom } = prefs.value
    const h = height.value || 500
    if (horizontal.value) {
      const min = Math.ceil(132 * 100 / h)
      const max = Math.max(min, Math.min(75, Math.floor(100 - 250 * 100 / h)))
      const auto = Math.min(Math.max(150, graphHeight.value), Math.max(150, h * .45 + 20))
      return { min, max, value: clamp(bottom || auto * 100 / h, min, max) }
    }
    const w = Math.max(900, width.value)
    const min = layout.value === 'jobs' ? Math.max(23, Math.ceil(285 * 100 / w)) : 44
    const max = layout.value === 'jobs' ? 48 : Math.min(74, Math.floor(100 - 350 * 100 / w))
    return { min, max, value: clamp(layout.value === 'jobs' ? jobs : 100 - right, min, max) }
  })
  watch(root, (el, _, cleanup) => {
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => {
      if (!el.clientWidth) return
      width.value = el.clientWidth
      height.value = el.clientHeight
    })
    observer.observe(el)
    cleanup(() => observer.disconnect())
  })

  let drag: { handle: HTMLElement; id: number } | undefined
  function save() {
    if (!user.value || drag) return
    try { localStorage.setItem(runKey(user.value), JSON.stringify(prefs.value)) } catch { /* In-memory preferences still work. */ }
  }
  function stop(event?: PointerEvent) {
    if (!drag || (event && event.pointerId !== drag.id)) return
    const { handle, id } = drag
    drag = undefined
    if (handle.hasPointerCapture(id)) handle.releasePointerCapture(id)
    save()
  }
  watch(user, id => {
    prefs.value = id ? migrateRunPrefs(id) ?? readPrefs(runKey(id)) : defaults()
  }, { immediate: true, flush: 'sync' })
  watch(prefs, save, { deep: true })
  watch([layout, narrow, root], () => stop())
  onUnmounted(stop)
  function start(event: PointerEvent) {
    if (event.button !== 0 || drag) return
    const handle = event.currentTarget as HTMLElement
    handle.setPointerCapture(event.pointerId)
    drag = { handle, id: event.pointerId }
  }
  function resize(value: number) {
    const size = clamp(value, split.value.min, split.value.max)
    if (horizontal.value) prefs.value.bottom = size
    else if (layout.value === 'jobs') prefs.value.jobs = size
    else prefs.value.right = 100 - size
  }
  function move(event: PointerEvent) {
    if (drag?.id !== event.pointerId || !root.value) return
    const box = root.value.getBoundingClientRect()
    resize(horizontal.value ? 100 * (event.clientY - box.top - 6) / box.height : 100 * (event.clientX - box.left - 6) / box.width)
  }
  function keydown(event: KeyboardEvent) {
    const { value, min, max } = split.value
    const [less, more] = horizontal.value ? ['ArrowUp', 'ArrowDown'] : ['ArrowLeft', 'ArrowRight']
    const sizes: Record<string, number> = { Home: min, End: max, [less]: value - 3, [more]: value + 3 }
    if (!Object.hasOwn(sizes, event.key)) return
    event.preventDefault()
    resize(sizes[event.key])
  }
  return { root, prefs, layout, narrow, horizontal, split, graphHeight, start, move, stop, keydown }
}
