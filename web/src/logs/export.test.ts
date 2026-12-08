import { afterEach, describe, expect, it, vi } from 'vitest'
import { readLogs } from '../api/logs'
import { collectLog, LogTooLarge } from './export'
import { stripTerminalControls } from './ansi'

vi.mock('../api/logs', () => ({ readLogs: vi.fn() }))
const read = vi.mocked(readLogs)

function page(next: number, texts: string[] = []) {
  return {
    status: 200, requestID: '',
    body: { next, gaps: [], chunks: texts.map((text, index) => ({ text, sequence: next + index, offset: 0 })) },
  }
}

afterEach(() => read.mockReset())

describe('log clipboard export', () => {
  it('reads all pages of the selected attempt and preserves text across boundaries', async () => {
    read.mockResolvedValueOnce(page(3, ['first\r\n\x1b[3']))
      .mockResolvedValueOnce(page(7, ['1m***\x1b[0m\tlast\n']))
      .mockResolvedValueOnce(page(7))
    const { signal } = new AbortController()
    await expect(collectLog('earlier-attempt', signal)).resolves.toBe('first\r\n***\tlast\n')
    expect(read.mock.calls.map(([id, cursor]) => [id, cursor])).toEqual([
      ['earlier-attempt', 0], ['earlier-attempt', 3], ['earlier-attempt', 7],
    ])
  })

  it('rejects oversize logs, interrupted reads and API errors', async () => {
    read.mockResolvedValueOnce(page(1, ['я'.repeat(2 * 1024 * 1024 + 1)]))
    const controller = new AbortController()
    await expect(collectLog('attempt', controller.signal)).rejects.toBeInstanceOf(LogTooLarge)
    controller.abort()
    await expect(collectLog('attempt', controller.signal)).rejects.toMatchObject({ name: 'AbortError' })
    read.mockResolvedValueOnce({ ...page(0), status: 403 })
    await expect(collectLog('attempt', new AbortController().signal)).rejects.toThrow('logs')
  })

  it('strips terminal links and cursor controls without changing literal markup', () => {
    expect(stripTerminalControls('\x1b]8;;https://example.invalid\x07<label>\x1b]8;;\x1b\\\x1b[2K\n'))
      .toBe('<label>\n')
  })
})
