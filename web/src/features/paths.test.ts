import { describe, expect, it } from 'vitest'
import { featureForPath } from './paths'

describe('featureForPath', () => {
  it('maps product routes to disabled capabilities', () => {
    expect(featureForPath('/projects')).toBe('projects')
    expect(featureForPath('/projects/abc/settings')).toBe('projects')
    expect(featureForPath('/admin/integrations/new')).toBe('integrations')
    expect(featureForPath('/admin/health')).toBe('platform.health')
  })

  it('returns null for the implemented status page and unknown paths', () => {
    expect(featureForPath('/')).toBeNull()
    expect(featureForPath('/not-a-section')).toBeNull()
  })
})
