import { describe, expect, it } from 'vitest'
import { sourceHref } from './source'

describe('sourceHref', () => {
  it('accepts an https commit URL', () => {
    expect(sourceHref('https://github.com/spektrium/Aproximity-Flow/commit/abc')).toBe(
      'https://github.com/spektrium/Aproximity-Flow/commit/abc',
    )
  })

  it('rejects credentials, queries, fragments and other schemes', () => {
    expect(sourceHref('https://user:token@github.com/spektrium/Aproximity-Flow')).toBe('')
    expect(sourceHref('https://github.com/spektrium/Aproximity-Flow?token=1')).toBe('')
    expect(sourceHref('http://github.com/spektrium/Aproximity-Flow')).toBe('')
    expect(sourceHref('javascript:alert(1)')).toBe('')
  })
})
