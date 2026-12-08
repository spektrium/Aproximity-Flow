import { readLogs } from '../api/logs'
import { stripTerminalControls } from './ansi'

const maxClipboardBytes = 4 * 1024 * 1024
export class LogTooLarge extends Error {}

export async function collectLog(attempt: string, signal: AbortSignal) {
  const parts: string[] = []
  const encoder = new TextEncoder()
  let bytes = 0
  let cursor = 0
  while (true) {
    signal.throwIfAborted()
    const result = await readLogs(attempt, cursor, signal)
    signal.throwIfAborted()
    if (result.status !== 200 || !result.body) throw new Error('logs')
    for (const chunk of result.body.chunks) {
      bytes += encoder.encode(chunk.text).length
      if (bytes > maxClipboardBytes) throw new LogTooLarge()
      parts.push(chunk.text)
    }
    const next = result.body.next
    if (next <= cursor) return stripTerminalControls(parts.join(''))
    cursor = next
  }
}
