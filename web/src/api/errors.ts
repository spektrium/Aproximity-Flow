export type Diagnostic = {
  field?: string
  file?: string
  line?: number
  column?: number
  code?: string
  message: string
  suggestion?: string
}

export type ApiFailure = {
  code: string
  message: string
  requestID: string
  diagnostics: Diagnostic[]
}

const secretLike = /(password|secret|token|authorization|private[_-]?key|BEGIN [A-Z ]*PRIVATE KEY)/i

export function readApiFailure(body: unknown, requestID = ''): ApiFailure {
  const record = isRecord(body) ? body : {}
  const diagnostics = [
    ...readList(record.field_errors),
    ...readList(record.failures),
    ...readList(record.diagnostics),
  ].filter(item => item.message)
  return {
    code: text(record.code),
    message: safeText(text(record.message)),
    requestID: text(record.request_id) || requestID,
    diagnostics,
  }
}

export function formatDiagnostics(failure: ApiFailure): string {
  const lines = failure.diagnostics.map(formatDiagnostic)
  if (failure.requestID) lines.push(`request_id: ${failure.requestID}`)
  return lines.filter(Boolean).join('\n')
}

export function formatDiagnostic(item: Diagnostic): string {
  const where = [item.file, item.field, item.line ? `line ${item.line}` : '', item.column ? `column ${item.column}` : ''].filter(Boolean).join(' · ')
  const detail = [item.message, item.suggestion].filter(Boolean).join(' ')
  return where ? `${where}: ${detail}` : detail
}

function readList(value: unknown): Diagnostic[] {
  if (!Array.isArray(value)) return []
  return value.flatMap(item => {
    if (!isRecord(item)) return []
    const message = safeText(text(item.message) || text(item.Message))
    if (!message) return []
    return [{
      field: text(item.field) || text(item.Field) || undefined,
      file: text(item.file) || text(item.File) || undefined,
      line: number(item.line) || number(item.Line) || undefined,
      column: number(item.column) || number(item.Column) || undefined,
      code: text(item.code) || text(item.Code) || undefined,
      message,
      suggestion: safeText(text(item.suggestion) || text(item.Suggestion)) || undefined,
    }]
  })
}

function safeText(value: string) {
  if (!value) return ''
  if (secretLike.test(value) && /-----BEGIN|Bearer |password=/i.test(value)) return ''
  if (value.includes('goroutine ') || value.includes('runtime/debug')) return ''
  return value.slice(0, 2000)
}

function text(value: unknown) {
  return typeof value === 'string' ? value : ''
}

function number(value: unknown) {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
