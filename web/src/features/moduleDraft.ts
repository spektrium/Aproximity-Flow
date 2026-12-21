import { dump } from 'js-yaml'
import type { ModuleDescriptor, ModuleField } from '../api/modules'

export type Draft = Record<string,string>
export const supported = ['string','path','url','duration','boolean','enum','integer','number','secret','array','string_map','object']
const reference = /^\$\{\{\s*secrets\.[A-Za-z_][A-Za-z0-9_]{0,63}\s*\}\}$/
const serializer = {noRefs:true,lineWidth:-1,forceQuotes:true,quotingType:'"'}

function parse(field: ModuleField, raw:string):unknown {
  if (field.type === 'secret' || field.sensitive) return reference.test(raw) ? raw : undefined
  if (field.type === 'array') {
    const values = raw.split(/\r?\n/).map(line => parse({name:field.name,type:field.item_type || 'string'},line))
    return values.length <= 32 && !values.includes(undefined) ? values : undefined
  }
  if (field.type === 'string_map') {
    const map:Record<string,string> = Object.create(null)
    for (const line of raw.split(/\r?\n/)) {
      const at = line.indexOf('=')
      const key = line.slice(0,at)
      if (at < 1 || !/^[\w.-]+$/.test(key) || Object.hasOwn(map,key) || line.includes('${{')) return
      map[key] = line.slice(at+1)
    }
    return map
  }
  if (field.type === 'boolean') return raw === 'true' ? true : raw === 'false' ? false : undefined
  if (field.type === 'integer' || field.type === 'number') {
    const n = Number(raw)
    if (!raw.trim() || !Number.isFinite(n) || (field.type === 'integer' && !Number.isSafeInteger(n))) return
    if ((field.min != null && n < field.min) || (field.max != null && n > field.max)) return
    return n
  }
  if (!supported.includes(field.type) || (field.enum && !field.enum.includes(raw))) return
  if (field.type === 'duration' && !/^(?:\d+(?:\.\d+)?(?:ms|s|m|h))+$/.test(raw)) return
  if (raw.includes('${{ secrets.') || reference.test(raw) || (field.required && !raw.trim())) return
  return raw
}

interface NestedStep { item:ModuleDescriptor; draft:Draft }

export function moduleDraft(item:ModuleDescriptor, draft:Draft, nested?:NestedStep): { step:Record<string,unknown>; issues:string[]; snippet:string; document:string } {
  const session = item.namespace === 'ssh' && item.name === 'session'
  const child = session && nested && nested.item.namespace !== 'ssh' && nested.item.contexts.includes('ssh')
    ? moduleDraft(nested.item,nested.draft) : undefined
  const issues = new Set<string>()
  function decode(fields:ModuleField[], prefix='') {
    const record:Record<string,unknown> = Object.create(null)
    for (const field of fields) {
      const path = prefix + field.name
      const raw = draft[path]
      const object = field.type === 'object'
      if (object && !field.required && !Object.keys(draft).some(id => id.startsWith(path+'.'))) continue
      if (!object && raw === undefined) {
        if (field.required) issues.add(path)
        continue
      }
      const value = object ? decode(field.properties ?? [],path+'.') : parse(field,raw!)
      if (value === undefined || (object && !Object.keys(value as object).length)) issues.add(path)
      else record[field.name] = value
      for (const name of field.conflicts ?? []) {
        if (draft[prefix+name] !== undefined) issues.add(path+' × '+prefix+name)
      }
    }
    return record
  }
  const inputs = decode(item.inputs)
  if (item.namespace === 'ssh') {
    if (!inputs.known_hosts && !inputs.pinned_host_key) issues.add('known_hosts / pinned_host_key')
    const auth = inputs.auth as Record<string,unknown> | undefined
    if (!auth?.private_key && (item.name === 'setup' || !auth?.password)) issues.add(item.name === 'setup' ? 'auth.private_key' : 'auth.private_key / auth.password')
    if (session && !child) issues.add('steps')
    if (child) for (const issue of child.issues) issues.add('steps[0].'+issue)
  }
  if (item.namespace === 'docker' && item.name === 'build' && inputs.load !== false && Array.isArray(inputs.platforms) && inputs.platforms.length > 1) issues.add('platforms × load')
  const uses = item.namespace + '.' + item.name + '@' + item.version
  const step:Record<string,unknown> = {uses, ...(Object.keys(inputs).length ? {with:inputs} : {})}
  if (child) step.steps = [child.step]
  return {
    step, issues:[...issues],
    snippet: dump([step], serializer).trimEnd(),
    document: dump({version:3,name:'Module',jobs:{example:{image:'alpine:3.22',steps:[step]}}},serializer),
  }
}
