export function pipelineWaitKey(status: string, jobs: { status: string; queue_reason?: string; queue_reasons?: string[] }[]): string {
  if (status !== 'blocked') return `engine.banner.${status}`
  if (jobs.some(job => job.status === 'awaiting_approval')) return 'ops.waitingApproval'
  if (jobs.some(job => job.status === 'waiting_lock')) return 'ops.waitingLock'
  if (jobs.some(job => job.status === 'manual')) return 'ops.waitingManual'
  const reasons = jobs.flatMap(job => job.queue_reasons?.length ? job.queue_reasons : job.queue_reason ? [job.queue_reason] : [])
  if (reasons.some(reason => reason.includes('lock'))) return 'ops.waitingLock'
  if (reasons.includes('dependencies')) return 'ops.waitingDependencies'
  if (reasons.includes('manual_action')) return 'ops.waitingManual'
  if (reasons.includes('approval')) return 'ops.waitingApproval'
  if (reasons.length) return 'ops.waitingRunner'
  return 'engine.banner.blocked'
}
