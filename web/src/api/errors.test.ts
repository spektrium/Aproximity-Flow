import { describe, expect, it } from 'vitest'
import { formatDiagnostics, readApiFailure } from './errors'

describe('API diagnostics', () => {
  it('keeps compiler field errors and request id', () => {
    const failure = readApiFailure({
      code: 'invalid',
      message: 'The pipeline document is not valid.',
      request_id: 'req-1',
      field_errors: [{
        field: 'jobs.plan.storage',
        code: 'duplicate',
        message: 'A storage path must be separate from other job data and artifacts.',
        line: 18,
        suggestion: 'Publish the file from only one path.',
      }],
    })
    expect(failure.code).toBe('invalid')
    expect(failure.diagnostics).toHaveLength(1)
    expect(formatDiagnostics(failure)).toContain('jobs.plan.storage')
    expect(formatDiagnostics(failure)).toContain('line 18')
    expect(formatDiagnostics(failure)).toContain('request_id: req-1')
  })

  it('reads discovery failures in public and legacy keys', () => {
    const current = readApiFailure({
      failures: [{ file: '.flow/pipelines/configure.yaml', field: 'jobs.configure_after_apply', line: 4, message: 'Job ids use lowercase letters, digits, and hyphens.', suggestion: 'Use hyphens.' }],
    })
    const legacy = readApiFailure({
      failures: [{ File: '.flow/pipelines/configure.yaml', Field: 'jobs.configure_after_apply', Line: 4, Message: 'Job ids use lowercase letters, digits, and hyphens.' }],
    })
    expect(current.diagnostics[0]?.file).toBe('.flow/pipelines/configure.yaml')
    expect(legacy.diagnostics[0]?.field).toBe('jobs.configure_after_apply')
  })

  it('drops stack traces and private key material', () => {
    const failure = readApiFailure({
      code: 'internal_error',
      message: 'goroutine 1 [running]: runtime/debug.Stack()',
      field_errors: [{ field: 'key', code: 'invalid', message: '-----BEGIN OPENSSH PRIVATE KEY-----\nabc' }],
    })
    expect(failure.message).toBe('')
    expect(failure.diagnostics).toHaveLength(0)
  })
})
