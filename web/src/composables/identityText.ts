import { useI18n } from 'vue-i18n'

export function useIdentityText() {
  const { t } = useI18n()

  function errorText(code: string) {
    const key = `identity.errors.${code || 'unknown'}`
    const value = t(key)
    return value === key ? t('identity.errors.unknown') : value
  }

  function fieldText(field: string) {
    const key = `identity.fields.${field}`
    const value = t(key)
    return value === key ? t('identity.fields.invalid') : value
  }

  return { errorText, fieldText }
}

export function safeNext(value: unknown) {
  if (typeof value !== 'string' || !value.startsWith('/')) return '/'
  try {
    const path = decodeURIComponent(value.split(/[?#]/)[0])
    if (/^\/\/|\\|[%\p{Cc}]|(?:^|\/)\.{1,2}(?:\/|$)/u.test(path)) return '/'
    if (/^\/(login|setup)(?:\/|$)/i.test(path)) return '/'
    return value
  } catch {
    return '/'
  }
}

export function authError(reason: unknown) {
  const status = typeof reason === 'object' && reason && 'status' in reason ? reason.status : 0
  if (!status) return 'network'
  if (status === 401) return 'invalid_credentials'
  if (status === 429) return 'rate_limited'
  if (status === 403) return 'csrf'
  return 'service'
}
