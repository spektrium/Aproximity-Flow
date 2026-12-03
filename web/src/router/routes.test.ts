import { describe, expect, it } from 'vitest'
import { routes } from '../router'

describe('production routes', () => {
  it('keeps unimplemented screens out of the product router', () => {
    expect(routes.map((route) => route.path)).toEqual([
      '/',
      '/system',
      '/login',
      '/setup',
      '/profile',
      '/admin/users',
      '/admin/integrations',
      '/admin/integrations/new',
      '/admin/integrations/:id/deliveries',
      '/admin/integrations/:id',
      '/admin/distribution',
      '/organizations',
      '/organizations/:id',
      '/projects',
      '/projects/import',
      '/projects/:id/settings',
      '/configuration',
      '/modules',
      '/pipelines',
      '/pipelines/:id',
      '/jobs/:id',
      '/artifacts',
      '/environments',
      '/admin/infrastructure',
      '/runners',
      '/runners/new',
      '/runners/:id',
      '/:pathMatch(.*)*',
    ])
    expect(routes.map((route) => route.path)).not.toContain('/schedules')
  })
})
