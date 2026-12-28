export function approvalDecisionError(status: number, code: string) {
  if (status === 403 || code === 'forbidden') return 'identity.errors.forbidden'
  if (status === 404 || code === 'not_found') return 'ux05.approvalMissing'
  if (status === 409 || code === 'conflict' || code === 'revoked') return 'ux05.approvalConflict'
  if (status === 400 || code === 'invalid' || code === 'invalid_field') return 'ux05.approvalInvalid'
  if (status === 0 || code === 'network') return 'errors.network'
  return 'errors.unknown'
}
