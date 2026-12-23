import { describe, expect, it } from 'vitest'
import { composeProtectedRef, validProtectedRef } from './protectedRefs'

describe('protected refs', () => {
  it('accepts exact branch and tag refs and rejects wildcards', () => {
    expect(validProtectedRef('refs/heads/main')).toBe(true)
    expect(validProtectedRef('refs/tags/v0.4.0')).toBe(true)
    expect(validProtectedRef('refs/heads/*')).toBe(false)
    expect(validProtectedRef('main')).toBe(false)
    expect(composeProtectedRef('branch', 'main')).toBe('refs/heads/main')
    expect(composeProtectedRef('tag', 'v0.4.0')).toBe('refs/tags/v0.4.0')
  })
})
