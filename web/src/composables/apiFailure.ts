import { useI18n } from 'vue-i18n'
import { formatDiagnostics, readApiFailure, type ApiFailure } from '../api/errors'
import { useIdentityText } from './identityText'

export function useApiFailure() {
  const { t, te } = useI18n()
  const { errorText } = useIdentityText()

  function describe(status: number, body: unknown, requestID = ''): { text: string; failure: ApiFailure; copy: string } {
    if (!status) {
      const failure = { code: 'network', message: '', requestID, diagnostics: [] }
      return { text: errorText('network'), failure, copy: 'network' }
    }
    const failure = readApiFailure(body, requestID)
    if (failure.diagnostics.length) {
      const heading = failure.code === 'invalid' ? t('ops.compilerFailed') : errorText(failure.code || 'unknown')
      return { text: heading, failure, copy: formatDiagnostics(failure) }
    }
    if (failure.code && te(`identity.errors.${failure.code}`)) {
      return { text: errorText(failure.code), failure, copy: [failure.code, failure.message, failure.requestID].filter(Boolean).join('\n') }
    }
    if (failure.message) {
      return { text: failure.message, failure, copy: formatDiagnostics(failure) || failure.message }
    }
    return { text: errorText(failure.code || 'unknown'), failure, copy: failure.code || 'unknown' }
  }

  return { describe }
}
