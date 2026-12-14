import { describe, expect, it } from 'vitest'
import { aggregate, clusterKey, playVisible, stageRows, type GroupableJob } from './jobGroups'

function job(partial: Partial<GroupableJob> & Pick<GroupableJob, 'id' | 'name'>): GroupableJob {
  return { stage: 'deploy', status: 'manual', ...partial }
}

describe('job groups', () => {
  it('keeps one group name distinct across stages and clusters a matrix', () => {
    expect(clusterKey(job({ id: '1', name: 'api', group: 'backend', group_key: 'build/backend' }))).toBe('build/backend')
    expect(clusterKey(job({ id: '2', name: 'api', group: 'backend', group_key: 'deploy/backend' }))).not.toBe('build/backend')
    expect(clusterKey(job({ id: '3', name: 'deploy-test-01', logical_name: 'deploy', instance_key: 'test-01' }))).toBe('deploy/matrix/deploy')
    expect(clusterKey(job({ id: '4', name: 'build' }))).toBeNull()
  })

  it('collapses two or more instances and leaves a single job alone', () => {
    const jobs = [
      job({ id: 'a', name: 'build', stage: 'build', status: 'succeeded' }),
      job({ id: 'b', name: 'deploy-test-01', logical_name: 'deploy', instance_key: 'test-01', matrix: { stand: 'test-01' } }),
      job({ id: 'c', name: 'deploy-test-02', logical_name: 'deploy', instance_key: 'test-02', matrix: { stand: 'test-02' }, status: 'failed' }),
    ]
    const rows = stageRows(jobs, '', '')
    expect(rows.map(row => row.kind)).toEqual(['job', 'group'])
    expect(rows[1].jobs).toHaveLength(2)
    expect(stageRows(jobs, 'test-02', '').flatMap(row => row.jobs).map(item => item.id)).toEqual(['c'])
    expect(stageRows(jobs, '', 'failed').flatMap(row => row.jobs).map(item => item.id)).toEqual(['c'])
  })

  it('does not call a mixed group successful', () => {
    const mixed = aggregate([
      job({ id: '1', name: 'a', status: 'succeeded' }),
      job({ id: '2', name: 'b', status: 'manual' }),
      job({ id: '3', name: 'c', status: 'failed' }),
    ])
    expect(mixed.tone).toBe('failed')
    expect(mixed.counts.passed).toBe(1)
    expect(mixed.counts.manual).toBe(1)
    const done = aggregate([
      job({ id: '1', name: 'a', status: 'succeeded' }),
      job({ id: '2', name: 'b', status: 'skipped' }),
    ])
    expect(done.tone).not.toBe('succeeded')
    const ready = aggregate([
      job({ id: '1', name: 'a', status: 'succeeded' }),
      job({ id: '2', name: 'b', status: 'succeeded' }),
    ])
    expect(ready.tone).toBe('succeeded')
  })

  it('keeps a hundred instances in one group', () => {
    const jobs = Array.from({ length: 100 }, (_, index) => job({
      id: String(index),
      name: `deploy-s${index}`,
      logical_name: 'deploy',
      instance_key: `s${index}`,
      matrix: { stand: `s${index}` },
    }))
    const rows = stageRows(jobs, 's42', '')
    expect(stageRows(jobs, '', '')).toHaveLength(1)
    expect(rows).toHaveLength(1)
    expect(rows[0].kind).toBe('job')
    expect(rows[0].jobs[0].instance_key).toBe('s42')
  })
})

describe('manual group actions', () => {
  it('sends each permitted visible job once and reports individual outcomes in order', async () => {
    const jobs = ['ok', 'hidden', 'blocked', 'running', 'denied', 'changed', 'offline'].map(id =>
      job({ id, name: id, status: id === 'running' ? 'running' : 'manual', play_blocked: id === 'blocked' ? 'forbidden' : undefined }))
    const sent: string[] = []
    const result = await playVisible(['ok', 'blocked', 'ok', 'running', 'denied', 'changed', 'offline'], jobs, async id => {
      sent.push(id)
      if (id === 'offline') throw new Error('network')
      return { status: id === 'ok' ? 204 : id === 'denied' ? 403 : 409 }
    }, () => true)
    expect(sent).toEqual(['ok', 'denied', 'changed', 'offline'])
    expect(result.map(item => item.outcome)).toEqual(['accepted', 'skipped', 'skipped', 'denied', 'conflict', 'uncertain'])
  })

  it('stops issuing requests on navigation and bounds concurrency', async () => {
    let count = 0
    const jobs = Array.from({ length: 128 }, (_, i) => job({ id: String(i), name: String(i) }))
    const results = await playVisible(jobs.map(item => item.id), jobs, async () => {
      count++
      return { status: 204 }
    }, () => count < 4)
    expect(count).toBe(4)
    expect(results.filter(row => row.outcome === 'skipped')).toHaveLength(124)
  })

  it('keeps approval failures and resource waits visible', () => {
    const jobs = ['waiting_lock', 'awaiting_approval', 'approval_rejected', 'approval_expired'].map(status => job({ id: status, name: status, status }))
    expect(aggregate(jobs)).toMatchObject({ tone: 'failed', counts: { failed: 2, blocked: 2 } })
  })
})
