import { watch, type InjectionKey, type Ref } from 'vue'
import type { Project } from '../api/identity'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from '../stores/preferences'

export function useShellChrome() {
  const i18n = useI18n()
  const preferences = usePreferencesStore()
  const { locale: selectedLocale } = storeToRefs(preferences)

  watch(selectedLocale, (value) => {
    i18n.locale.value = value
  }, { immediate: true })

  watch(i18n.locale, () => {
    document.title = i18n.t('shell.name')
  }, { immediate: true })

  return { preferences, t: i18n.t }
}

export const shellProject: InjectionKey<Ref<Project | undefined>> = Symbol('shellProject')
