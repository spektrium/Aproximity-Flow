import { describe, expect, it } from 'vitest'
import { createAppRouter, routes } from '../router'
import { createMemoryHistory } from 'vue-router'

describe('production routes', () => {
  it('keeps unimplemented screens out of the product router', () => {
    expect(routes.map((route) => route.path)).toEqual([
      '/',
      '/system',
      '/admin',
      '/admin/system',
      '/admin/audit',
      '/admin/organizations',
      '/admin/organizations/:id',
      '/organizations/:id/access/:group?',
      '/projects/:id/access',
      '/projects/:id/audit',
      '/projects/:id',
      '/projects/:id/schedules',
      '/schedules',
      '/login',
      '/setup',
      '/profile',
      '/admin/users',
      '/admin/integrations',
      '/integrations',
      '/secret-providers',
      '/secret-providers/new',
      '/secret-providers/:id',
      '/admin/secret-providers/network',
      '/admin/integrations/new',
      '/integrations/new',
      '/admin/integrations/:id/deliveries',
      '/integrations/:id/deliveries',
      '/admin/integrations/:id',
      '/integrations/:id',
      '/admin/distribution',
      '/organizations',
      '/organizations/:id',
      '/projects',
      '/projects/new',
      '/projects/import',
      '/projects/:id/settings',
      '/projects/:id/pipelines/variables',
      '/projects/:id/settings/variables',
      '/projects/:id/variables',
      '/projects/:id/pipelines/secrets',
      '/projects/:id/settings/secrets',
      '/projects/:id/secrets',
      '/configuration',
      '/modules',
      '/pipelines',
      '/pipelines/:id',
      '/jobs/:id',
      '/artifacts',
      '/project-storage',
      '/infrastructure/states',
      '/environments',
      '/admin/infrastructure',
      '/runners',
      '/runners/new',
      '/runners/:id',
      '/admin/runners',
      '/admin/runners/new',
      '/admin/runners/:id',
      '/:pathMatch(.*)*',
    ])
    expect(routes.map((route) => route.path)).toContain('/schedules')
  })
})

describe('project home', () => {
  it('keeps /projects/:id on the project overview', async () => {
    const router = createAppRouter(createMemoryHistory())
    await router.push('/projects/demo')
    expect(router.currentRoute.value.name).toBe('project')
    expect(router.currentRoute.value.params.id).toBe('demo')
  })
})

describe('project CI/CD navigation', () => {
  it.each([
    ['/projects/demo/settings/variables', 'variables'],
    ['/projects/demo/variables', 'variables'],
    ['/projects/demo/settings?tab=secrets', 'secrets'],
    ['/projects/demo/settings#variables', 'variables'],
  ])('redirects %s to the canonical project route', async (path, section) => {
    const router = createAppRouter(createMemoryHistory())
    await router.push(path)
    expect(router.currentRoute.value.path).toBe(`/projects/demo/pipelines/${section}`)
    expect(router.currentRoute.value.params.id).toBe('demo')
  })
})

describe('legacy administration URLs', () => {
  it.each(['/runners', '/runners/new', '/runners/abc', '/system'])('keeps %s protected', async path => {
    const router = createAppRouter(createMemoryHistory())
    await router.push(path)
    expect(router.currentRoute.value.path).toBe('/admin' + path)
    expect(router.currentRoute.value.meta.permission).toBe('platform.admin.access')
  })
})
