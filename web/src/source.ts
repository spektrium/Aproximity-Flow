export function sourceHref(value: unknown): string {
  if (typeof value !== 'string' || value.length === 0 || value.length > 512) return ''
  let url: URL
  try {
    url = new URL(value)
  } catch {
    return ''
  }
  if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash) return ''
  return url.href
}
