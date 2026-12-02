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
      '/organizations',
      '/organizations/:id',
      '/projects',
      '/projects/:id/settings',
      '/configuration',
      '/pipelines',
      '/pipelines/:id',
      '/jobs/:id',
      '/artifacts',
      '/runners',
      '/runners/new',
      '/runners/:id',
      '/:pathMatch(.*)*',
    ])
    expect(routes.map((route) => route.path)).not.toContain('/schedules')
  })
})
