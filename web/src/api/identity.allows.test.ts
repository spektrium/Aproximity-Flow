import { describe, expect, it } from 'vitest'
import { allows } from './identity'

describe('project permission checks', () => {
  it('honors delegated custom-role grants', () => {
    const project = { role: 'read', permissions: ['project.read', 'pipeline.write', 'secret.manage', 'state.read'] }
    expect(allows(project, 'pipeline.write')).toBe(true)
    expect(allows(project, 'secret.manage')).toBe(true)
    expect(allows(project, 'state.read')).toBe(true)
    expect(allows(project, 'state.manage')).toBe(false)
  })

  it('keeps built-in developer and maintainer semantics', () => {
    expect(allows({ role: 'write', permissions: ['pipeline.write', 'variable.manage'] }, 'pipeline.write')).toBe(true)
    expect(allows({ role: 'write', permissions: ['pipeline.write'] }, 'secret.manage')).toBe(false)
    expect(allows({ role: 'admin', permissions: ['secret.manage', 'state.manage'] }, 'state.manage')).toBe(true)
    expect(allows({ role: 'read', permissions: ['project.read'] }, 'pipeline.write')).toBe(false)
    expect(allows({ role: 'read', permissions: ['environment.deploy', 'environment.approve'] }, 'environment.deploy')).toBe(true)
    expect(allows({ role: 'admin', permissions: ['environment.deploy', 'audit.read'] }, 'audit.read')).toBe(true)
  })
})
