import { describe, expect, it } from 'vitest'
import { approvalDecisionError } from './approvalError'

describe('approval decision errors', () => {
  it('keeps forbidden, missing, conflict, validation, and network distinct', () => {
    expect(approvalDecisionError(403, 'forbidden')).toBe('identity.errors.forbidden')
    expect(approvalDecisionError(404, 'not_found')).toBe('ux05.approvalMissing')
    expect(approvalDecisionError(409, 'conflict')).toBe('ux05.approvalConflict')
    expect(approvalDecisionError(409, 'revoked')).toBe('ux05.approvalConflict')
    expect(approvalDecisionError(400, 'invalid_field')).toBe('ux05.approvalInvalid')
    expect(approvalDecisionError(0, 'network')).toBe('errors.network')
    expect(approvalDecisionError(500, 'internal')).toBe('errors.unknown')
  })
})
