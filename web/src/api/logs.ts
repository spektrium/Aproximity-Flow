import { getJSON } from './client'

export interface LogChunk {
  sequence: number
  offset: number
  text: string
  received_at?: string
}

export type LogLine = { number: number; text: string; gap: boolean; receivedAt?: string }

export interface LogGap {
  after: number
  before: number
}

export interface LogPage {
  chunks: LogChunk[]
  gaps: LogGap[]
  next: number
}

export interface JobAttempt {
  id: string
  number: number
  status: string
  result?: string
}

export interface JobDetail {
  project_id: string
  id: string
  name: string
  status: string
  pipeline_id: string
  attempts: JobAttempt[]
}

export function readLogs(attemptID: string, after = 0, signal?: AbortSignal) {
  return getJSON<LogPage>(`/api/v1/attempts/${attemptID}/logs?after=${after}`, signal)
}

export function getJob(id: string) {
  return getJSON<JobDetail>(`/api/v1/jobs/${id}`)
}

export function logDownloadURL(attemptID: string) {
  return `/api/v1/attempts/${attemptID}/logs?download=1`
}
