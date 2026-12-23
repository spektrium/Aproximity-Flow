const pattern = /^refs\/(heads|tags)\/[A-Za-z0-9][A-Za-z0-9._/-]{0,200}$/

export function validProtectedRef(ref: string): boolean {
  if (ref.includes('..') || ref.includes('//') || ref.endsWith('/') || ref.endsWith('.lock') || ref.includes('refs/pull/')) return false
  return pattern.test(ref)
}

export function composeProtectedRef(kind: 'branch' | 'tag', name: string): string {
  const leaf = name.trim().replace(/^refs\/(heads|tags)\//, '')
  return `${kind === 'tag' ? 'refs/tags/' : 'refs/heads/'}${leaf}`
}
