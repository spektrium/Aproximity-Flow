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
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//') && !value.startsWith('/login') ? value : '/'
}
