import { getJSON } from './client'

export interface ModuleField {
  name: string
  type: string
  description?: string
  required?: boolean
  sensitive?: boolean
}

export interface ModuleDescriptor {
  namespace: string
  name: string
  version: string
  description: string
  inputs: ModuleField[]
  outputs: ModuleField[]
  capabilities: string[]
  contexts: string[]
  side_effect: string
  retry_safe: boolean
  deprecated?: boolean
}

export function listModules() {
  return getJSON<{ items: ModuleDescriptor[] }>('/api/v1/modules')
}
