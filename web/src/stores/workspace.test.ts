import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useSessionStore } from './session'
import { useWorkspaceStore } from './workspace'

const listOrganizations = vi.fn()

vi.mock('../api/identity', async () => {
  const actual = await vi.importActual<typeof import('../api/identity')>('../api/identity')
  return { ...actual, listOrganizations: (...args: unknown[]) => listOrganizations(...args) }
})

describe('workspace scope', () => {
  beforeEach(() => {
    localStorage.clear()
    listOrganizations.mockReset()
    setActivePinia(createPinia())
  })

  it('selects the only organization and refuses an ambiguous mutation target', async () => {
    const session = useSessionStore()
    session.user = { id: 'user-1', username: 'ada', email: 'ada@example.test', display_name: 'Ada', platform_role: 'admin', status: 'active', created_at: '' }
    listOrganizations.mockResolvedValue({
      status: 200,
      body: { items: [{ id: 'org-1', name: 'Default', slug: 'default', role: 'owner', created_at: '' }] },
    })
    const workspace = useWorkspaceStore()
    await workspace.load()
    expect(workspace.single).toBe(true)
    expect(workspace.selected).toBe('org-1')
    expect(workspace.unambiguousManageable()?.id).toBe('org-1')

    listOrganizations.mockResolvedValue({
      status: 200,
      body: {
        items: [
          { id: 'org-1', name: 'North', slug: 'north', role: 'owner', created_at: '' },
          { id: 'org-2', name: 'South', slug: 'south', role: 'owner', created_at: '' },
        ],
      },
    })
    await workspace.load()
    localStorage.setItem('aflow.workspace.user-1', JSON.stringify({ version: 1, side: true, query: 'private' }))
    workspace.select('org-2')
    expect(localStorage.getItem('aflow.workspace.user-1')).toBe('org-2')
    const saved = localStorage.getItem('aflow.runWorkspace.user-1')!
    expect(JSON.parse(saved)).toMatchObject({ version: 2, side: true })
    expect(saved).not.toContain('private')
    workspace.select('org-1')
    expect(localStorage.getItem('aflow.runWorkspace.user-1')).toBe(saved)
    expect(workspace.multiple).toBe(true)
    expect(workspace.unambiguousManageable()).toBeUndefined()
  })
})
