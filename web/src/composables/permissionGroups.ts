const families: Record<string, string> = {
  project: 'access.project', group: 'access.project', pipeline: 'nav.pipelines', job: 'nav.pipelines',
  schedule: 'nav.pipelines', variable: 'ux.credentials', secret: 'ux.credentials',
  environment: 'shell.items.environments', artifact: 'ux.resources', storage: 'ux.resources',
  state: 'ux.resources', audit: 'access.audit',
}

export function permissionGroups(keys: string[]) {
  const groups = new Map<string,string[]>()
  for (const key of keys) {
    const family = key.split('.')[0]!
    const label = Object.hasOwn(families,family) ? families[family]! : 'dashboard.other'
    if (!groups.has(label)) groups.set(label,[])
    groups.get(label)!.push(key)
  }
  return Array.from(groups, ([label,items]) => ({label,items}))
}
