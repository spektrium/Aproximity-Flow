import { describe, expect, it } from 'vitest'
import { pipelineWaitKey } from './waitReason'

describe('pipeline wait labels', () => {
  it('does not call an approval gate a manual job', () => {
    expect(pipelineWaitKey('blocked', [{ status: 'awaiting_approval' }])).toBe('ops.waitingApproval')
    expect(pipelineWaitKey('blocked', [{ status: 'manual' }])).toBe('ops.waitingManual')
    expect(pipelineWaitKey('blocked', [{ status: 'waiting_lock' }])).toBe('ops.waitingLock')
    expect(pipelineWaitKey('blocked', [{ status: 'queued', queue_reason: 'dependencies' }])).toBe('ops.waitingDependencies')
    expect(pipelineWaitKey('blocked', [{ status: 'queued', queue_reason: 'runners_busy' }])).toBe('ops.waitingRunner')
  })
})
