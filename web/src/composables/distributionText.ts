import { useI18n } from 'vue-i18n'

export function useDistributionText() {
  const { t } = useI18n()

  function catalogText(group: 'sourceLabel' | 'policyLabel' | 'trustLabel' | 'detail', value?: string) {
    if (!value) return '—'
    const key = `distribution.${group}.${value}`
    const text = t(key)
    return text === key ? value : text
  }

  return { catalogText }
}
