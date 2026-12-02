import { describe, expect, it } from 'vitest'
import { cancelRun, retryRun, runManual } from './actions'
import { freshRun } from './fixtures'

describe('preview pipeline actions', () => {
  it('cancels a running pipeline and then allows retry', () => {
    const run = freshRun()
    expect(retryRun(run, 'operator', run.revision)).toEqual({ ok: false, code: 'invalid_state' })
    expect(cancelRun(run, 'reader', run.revision)).toEqual({ ok: false, code: 'forbidden' })
    const canceled = cancelRun(run, 'operator', run.revision)
    expect(canceled.ok).toBe(true)
    if (!canceled.ok) return
    expect(canceled.run.status).toBe('canceled')
    expect(canceled.run.jobs.find((job) => job.id === 'test')?.status).toBe('canceled')
    expect(canceled.run.jobs.find((job) => job.id === 'lint')?.status).toBe('success')
    expect(retryRun(canceled.run, 'operator', canceled.run.revision).ok).toBe(true)
    expect(cancelRun(run, 'operator', run.revision + 1)).toEqual({ ok: false, code: 'conflict' })
  })

  it('runs a manual job only after its dependencies succeed', () => {
    const run = freshRun()
    expect(runManual(run, 'publish', 'operator', run.revision)).toEqual({ ok: false, code: 'invalid_state' })
    const started = runManual(run, 'notify', 'operator', run.revision)
    expect(started.ok).toBe(true)
    if (!started.ok) return
    expect(started.run.jobs.find((job) => job.id === 'notify')?.status).toBe('pending')
    expect(runManual(run, 'notify', 'reader', run.revision)).toEqual({ ok: false, code: 'forbidden' })
  })
})
