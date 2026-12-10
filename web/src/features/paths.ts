const known: Record<string, string> = {
  '/projects': 'projects',
  '/pipelines': 'pipelines',
  '/jobs': 'jobs',
  '/runners': 'runners',
  '/runners/new': 'runners',
  '/artifacts': 'artifacts',
  '/infrastructure/states': 'infrastructure.states',
  '/environments': 'deployments',
  '/schedules': 'schedules',
  '/configuration': 'configuration',
  '/analytics': 'analytics',
  '/queue': 'queue',
  '/organizations': 'organizations',
  '/login': 'identity',
  '/setup': 'identity',
  '/profile': 'identity',
  '/admin/integrations': 'integrations',
  '/admin/integrations/new': 'integrations',
  '/projects/import': 'integrations',
  '/admin/distribution': 'runner.distribution',
  '/admin/infrastructure': 'deployments',
  '/admin/users': 'identity',
  '/admin/audit': 'audit',
  '/admin/features': 'platform.features',
  '/admin/health': 'platform.health',
}

export function featureForPath(path: string): string | null {
  const normalized = path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path
  if (known[normalized]) {
    return known[normalized]
  }
  const match = Object.keys(known)
    .sort((a, b) => b.length - a.length)
    .find((prefix) => normalized === prefix || normalized.startsWith(prefix + '/'))
  return match ? known[match] : null
}
