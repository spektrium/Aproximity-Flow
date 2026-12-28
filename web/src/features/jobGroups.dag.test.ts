import { describe, expect, it } from 'vitest'
import { dagColumns, dependencyDepth, dagJobSpan, memberHeight, rowSpan, visibleMembers } from './jobGroups'

function job(name: string, needs: string[] = []) {
  return { id: name, name, stage: 'main', status: 'pending', needs }
}

describe('DAG layout', () => {
  it('places a five-job chain left to right', () => {
    const jobs = [job('preflight'), job('plan', ['preflight']), job('apply', ['plan']), job('inventory', ['apply']), job('configure', ['inventory'])]
    expect([...dependencyDepth(jobs).values()]).toEqual([0, 1, 2, 3, 4])
    expect(dagColumns(jobs, '', '').map(column => column.rows.map(row => row.jobs[0].name))).toEqual([
      ['preflight'], ['plan'], ['apply'], ['inventory'], ['configure'],
    ])
  })

  it('keeps independent jobs in the first column and fans a diamond', () => {
    const parallel = [job('a'), job('b')]
    expect(dagColumns(parallel, '', '')).toHaveLength(1)
    const diamond = [job('root'), job('left', ['root']), job('right', ['root']), job('join', ['left', 'right'])]
    const columns = dagColumns(diamond, '', '')
    expect(columns).toHaveLength(3)
    expect(columns[1].rows.map(row => row.jobs[0].name).sort()).toEqual(['left', 'right'])
    expect(columns[2].rows[0].jobs[0].name).toBe('join')
  })

  it('keeps a single job, long names, and matrix members readable', () => {
    expect(dagColumns([job('only')], '', '')).toHaveLength(1)
    const long = job('configure-virtual-machines-after-apply-with-a-long-name')
    expect(dagColumns([long], '', '')[0].rows[0].jobs[0].name).toBe(long.name)
    const matrix = [
      { ...job('deploy-a'), group: 'stands', logical_name: 'deploy', instance_key: 'a' },
      { ...job('deploy-b'), group: 'stands', logical_name: 'deploy', instance_key: 'b' },
    ]
    expect(dagColumns(matrix, '', '')[0].rows).toHaveLength(1)
  })

  it('lays out 20, 50 and 100 independent jobs without dropping nodes', () => {
    for (const count of [20, 50, 100]) {
      const jobs = Array.from({ length: count }, (_, index) => job(`job-${index}`))
      const columns = dagColumns(jobs, '', '')
      expect(columns).toHaveLength(1)
      expect(columns[0].rows).toHaveLength(count)
    }
  })
})

it('reserves a full card and bounds expanded matrix height by visible members', () => {
  expect(rowSpan('job', 1, false, dagJobSpan)).toBe(72 + 6)
  expect(rowSpan('group', 160, false, dagJobSpan)).toBe(dagJobSpan)
  expect(rowSpan('group', 160, true, dagJobSpan)).toBe(dagJobSpan + visibleMembers * memberHeight + 12)
})
