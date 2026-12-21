import { getJSON } from './client'

export interface ModuleField {
  name: string
  type: string
  description?: string
  required?: boolean
  sensitive?: boolean
  default?: unknown
  enum?: string[]
  min?: number
  max?: number
  item_type?: string
  properties?: ModuleField[]
  conflicts?: string[]
}

export interface ModuleDescriptor {
  namespace: string
  name: string
  version: string
  description: string
  inputs: ModuleField[]
  outputs: ModuleField[] | null
  capabilities: string[] | null
  contexts: string[]
  side_effect: string
  retry_safe: boolean
  deprecated?: boolean
  secrets: string[] | null
  executables: string[] | null
  timeout: string
  network: boolean
  filesystem: string
  privilege: string
  examples: string[] | null
}

export function listModules() {
  return getJSON<{ items: ModuleDescriptor[] }>('/api/v1/modules')
}
